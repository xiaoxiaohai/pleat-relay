"""Check a Pleat gateway and relay from an external IPv4 network (stdlib only)."""
import argparse
import base64
from contextlib import closing
import getpass
import hashlib
import hmac
import http.client
import os
import re
import socket
import ssl
import struct
import sys
import time
from urllib.parse import urlsplit

COOKIE = 0x2112A442
BIND, ALLOCATE, PERMISSION = 1, 3, 8
SEND, DATA = 0x16, 0x17
USER, INTEGRITY, ERROR = 6, 8, 9
PEER, PAYLOAD, REALM, NONCE, RELAY, TRANSPORT, MAPPED = 0x12, 0x13, 0x14, 0x15, 0x16, 0x19, 0x20


def attribute(kind, value):
    return struct.pack("!HH", kind, len(value)) + value + bytes(-len(value) % 4)


def message(kind, txn, attrs=(), key=None):
    body = b"".join(attribute(k, v) for k, v in attrs)
    header = struct.pack("!HHI12s", kind, len(body) + (24 if key else 0), COOKIE, txn)
    if key:
        body += attribute(INTEGRITY, hmac.digest(key, header + body, "sha1"))
    return header + body


def decode(packet, key=None):
    if len(packet) < 20:
        raise ValueError("short STUN header")
    kind, length, cookie, txn = struct.unpack_from("!HHI12s", packet)
    if cookie != COOKIE or kind & 0xc000 or length % 4 or length + 20 != len(packet):
        raise ValueError("invalid STUN framing")
    attrs = {}
    pos = 20
    while pos < len(packet):
        tag, size = struct.unpack_from("!HH", packet, pos)
        end = pos + 4 + size
        if end > len(packet):
            raise ValueError("truncated STUN attribute")
        value = packet[pos + 4:end]
        attrs[tag] = value
        if tag == INTEGRITY and key:
            signed = packet[:2] + struct.pack("!H", end - 20) + packet[4:pos]
            if not hmac.compare_digest(value, hmac.digest(key, signed, "sha1")):
                raise ValueError("invalid STUN message integrity")
            break
        pos = end + (-size % 4)
    if key and INTEGRITY not in attrs:
        raise ValueError("missing STUN message integrity")
    return kind, txn, attrs


def xor_address(address):
    ip, port = address
    return struct.pack("!BBHI", 0, 1, port ^ (COOKIE >> 16),
                       int.from_bytes(socket.inet_aton(ip), "big") ^ COOKIE)


def address(raw):
    zero, family, port, ip = struct.unpack("!BBHI", raw)
    if zero or family != 1:
        raise ValueError("expected an IPv4 address")
    return socket.inet_ntoa((ip ^ COOKIE).to_bytes(4, "big")), port ^ (COOKIE >> 16)


def exact(sock, size):
    data = bytearray()
    while len(data) < size:
        chunk = sock.recv(size - len(data))
        if not chunk:
            raise OSError("TURN/TLS connection closed")
        data.extend(chunk)
    return data


class Turn:
    def __init__(self, sock, dest, user, password):
        self.sock, self.dest = sock, dest  # dest is None on the TLS stream
        self.user, self.password = user.encode(), password.encode()
        self.auth = []
        self.key = None

    def send(self, packet):
        if self.dest:
            self.sock.sendto(packet, self.dest)
        else:
            self.sock.sendall(packet)

    def receive(self):
        if self.dest:
            data, sender = self.sock.recvfrom(65535)
            if sender != self.dest:
                raise ValueError("unexpected TURN response source")
            return data
        header = exact(self.sock, 20)
        return header + exact(self.sock, struct.unpack_from("!H", header, 2)[0])

    def request(self, kind, attrs=(), *, expected=0):
        for attempt in range(2):
            txn = os.urandom(12)
            self.send(message(kind, txn, [*attrs, *self.auth], self.key))
            raw = self.receive()
            reply, response_id, values = decode(raw)
            if response_id != txn:
                raise ValueError("TURN transaction mismatch")
            if reply == kind | 0x100:
                if expected:
                    raise ValueError(f"permission should have been denied ({expected})")
                return decode(raw, self.key)[2]
            if reply != kind | 0x110 or len(values.get(ERROR, b"")) < 4:
                raise ValueError("unexpected TURN response")
            code = values[ERROR][2] * 100 + values[ERROR][3]
            if code == expected:
                return decode(raw, self.key)[2]
            if attempt or code not in (401, 438):
                raise ValueError(f"TURN request {kind} returned {code}")
            realm = values[REALM]
            self.key = hashlib.md5(b":".join([self.user, realm, self.password])).digest()
            self.auth = [(USER, self.user), (REALM, realm), (NONCE, values[NONCE])]
        raise ValueError("TURN authentication failed")


def relay_check(sock, dest, ip, user, password):
    turn = Turn(sock, dest, user, password)
    turn.request(BIND)
    allocated = turn.request(ALLOCATE, [(TRANSPORT, b"\x11\0\0\0")])
    relay = address(allocated[RELAY])
    if relay[0] != ip or not 49152 <= relay[1] <= 49400:
        raise ValueError(f"unexpected advertised relay address {relay}")
    for blocked in ("127.0.0.1", "169.254.169.254"):
        turn.request(PERMISSION, [(PEER, xor_address((blocked, 9)))], expected=403)
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as peer:
        peer.settimeout(5)
        mapped = Turn(peer, (ip, 3478), "", "").request(BIND)[MAPPED]
        peer_addr = address(mapped)
        turn.request(PERMISSION, [(PEER, mapped)])
        incoming, outgoing = os.urandom(32), os.urandom(32)
        peer.sendto(incoming, relay)
        kind, _, attrs = decode(turn.receive())
        if kind != DATA or attrs[PAYLOAD] != incoming or address(attrs[PEER]) != peer_addr:
            raise ValueError("inbound relay payload or source mismatch")
        turn.send(message(SEND, os.urandom(12), [(PEER, mapped), (PAYLOAD, outgoing)]))
        data, sender = peer.recvfrom(4096)
        if sender != relay or data != outgoing:
            raise ValueError("outbound relay payload or source mismatch")


class Failure(Exception):
    def __init__(self, category, detail):
        self.category = category
        super().__init__(f"{category}  {detail}")


def tls_socket(host, port):
    ctx = ssl.create_default_context()
    with closing(socket.create_connection((host, port), timeout=5)) as raw:
        sock = ctx.wrap_socket(raw, server_hostname=host)
    try:
        if ssl.cert_time_to_seconds(sock.getpeercert()["notAfter"]) <= time.time() + 7 * 86400:
            raise ssl.SSLCertVerificationError("certificate expires within seven days")
        return sock
    except BaseException:
        sock.close()
        raise


def pinned_tls_socket(host, port, gw_pin):
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.minimum_version = ssl.TLSVersion.TLSv1_2
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_NONE
    with closing(socket.create_connection((host, port), timeout=5)) as raw:
        sock = ctx.wrap_socket(raw, server_hostname=host)
    try:
        der = sock.getpeercert(binary_form=True)
        if not hmac.compare_digest(hashlib.sha256(der).hexdigest(), gw_pin):
            raise ssl.SSLCertVerificationError("gateway certificate fingerprint mismatch")
        return sock
    except BaseException:
        sock.close()
        raise


class PinnedHTTPSConnection(http.client.HTTPSConnection):
    def __init__(self, host, port, gw_pin):
        super().__init__(host, port, timeout=5)
        self.gw_pin = gw_pin

    def connect(self):
        self.sock = pinned_tls_socket(self.host, self.port, self.gw_pin)


def status(domain, path, upgrade=False, *, gw_pin=None):
    host = urlsplit("//" + domain)
    conn = (PinnedHTTPSConnection(host.hostname, host.port or 8443, gw_pin) if gw_pin is not None
            else http.client.HTTPSConnection(host.hostname, host.port or 443, timeout=5))
    with closing(conn):
        headers = {}
        if upgrade:
            headers = {"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13",
                       "Sec-WebSocket-Key": base64.b64encode(os.urandom(16)).decode()}
        conn.request("GET", path, headers=headers)
        return conn.getresponse().status


def check(domain, user, password, *, gw_pin=None, port=None):
    category = "GATEWAY_UNREACHABLE"
    try:
        host = urlsplit("//" + domain)
        if not host.hostname or host.netloc != domain or host.username is not None or host.password is not None:
            raise ValueError("expected a gateway hostname and optional HTTPS port")
        if gw_pin is not None and (not isinstance(gw_pin, str) or not re.fullmatch("[0-9a-f]{64}", gw_pin)):
            raise Failure("TLS_CERT_INVALID", "expected a 64-character lowercase gateway fingerprint")
        if port is not None:
            if not 1 <= port <= 65535 or (host.port is not None and host.port != port):
                raise ValueError("invalid or conflicting gateway port")
        port = port or host.port or (8443 if gw_pin is not None else 443)
        if host.port is None and (port != 443 or gw_pin is not None):
            domain = f"{host.netloc}:{port}"
        ip = socket.gethostbyname(host.hostname)
        options = {}
        if gw_pin is None:
            with tls_socket(host.hostname, port):
                pass
        else:
            options["gw_pin"] = gw_pin
        if status(domain, "/r/health", **options) != 204 or status(domain, "/r/register", upgrade=True, **options) != 401:
            raise ValueError("expected health 204 and WebSocket handshake 401")
        category = "COMMERCIAL_ROUTE_LEAK"
        if status(domain, "/r/update", **options) != 404:
            raise ValueError("/r/update did not return 404")
        category = "TURN_RELAY_FAILED"
        stream = (socket.create_connection((ip, 3478), timeout=5) if gw_pin is not None
                  else tls_socket(host.hostname, 5349))
        with stream as tcp:
            with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
                udp.settimeout(5)
                relay_check(udp, (ip, 3478), ip, user, password)
            relay_check(tcp, None, ip, user, password)
    except ssl.SSLError as exc:
        raise Failure("TLS_CERT_INVALID", str(exc)) from exc
    except (OSError, ValueError, KeyError, struct.error, http.client.HTTPException) as exc:
        raise Failure(category, str(exc)) from exc


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    target = parser.add_mutually_exclusive_group(required=True)
    target.add_argument("--domain")
    target.add_argument("--ip", dest="domain")
    parser.add_argument("--gw-pin")
    parser.add_argument("--port", type=int)
    parser.add_argument("--turn-user", default=os.environ.get("PLEAT_TURN_USER"), help="defaults to PLEAT_TURN_USER")
    passwords = parser.add_mutually_exclusive_group()
    passwords.add_argument("--turn-pass", default=os.environ.get("PLEAT_TURN_PASS"), help="defaults to PLEAT_TURN_PASS")
    passwords.add_argument("--turn-pass-stdin", action="store_true",
                           help="read one password line from stdin, with hidden input on a terminal")
    args = parser.parse_args()
    if not args.turn_user:
        parser.error("supply --turn-user or PLEAT_TURN_USER")
    if args.turn_pass_stdin:
        try:
            args.turn_pass = (getpass.getpass("TURN password: ") if sys.stdin.isatty()
                              else sys.stdin.readline().rstrip("\r\n"))
        except EOFError:
            parser.error("expected a TURN password on stdin")
    if not args.turn_pass:
        parser.error("supply --turn-pass-stdin, PLEAT_TURN_PASS or --turn-pass")
    try:
        check(args.domain, args.turn_user, args.turn_pass, gw_pin=args.gw_pin, port=args.port)
    except Failure as exc:
        sys.exit(str(exc))
    if args.gw_pin is not None:
        print("OK  pinned HTTPS/WSS, commercial route isolation, UDP and TCP bidirectional relay")
    else:
        print("OK  HTTPS/WSS, both certificates, commercial route isolation, UDP and TLS bidirectional relay")


if __name__ == "__main__":
    main()
