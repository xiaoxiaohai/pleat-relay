# Pleat Relay

[![AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](https://github.com/xiaoxiaohai/pleat-relay/blob/main/LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/xiaoxiaohai/pleat-relay/ci.yml?branch=main&label=CI)](https://github.com/xiaoxiaohai/pleat-relay/actions/workflows/ci.yml)
[![Latest Release](https://img.shields.io/github/v/release/xiaoxiaohai/pleat-relay?label=release)](https://github.com/xiaoxiaohai/pleat-relay/releases/latest)
[![GHCR Container Image](https://img.shields.io/static/v1?label=GHCR&message=xiaoxiaohai/pleat-relay&color=blue)](https://ghcr.io/xiaoxiaohai/pleat-relay)

[简体中文](README.zh-CN.md)

Pleat lets a phone control a single window on a distant computer. Pleat Relay is its official self-hosted signaling gateway and WebRTC relay kit. Like RustDesk Server, it lets you run the rendezvous and relay infrastructure yourself. When the phone and computer can reach each other, media goes directly between them. Otherwise it can pass through your coturn server.

## Option 1 · Two-minute public IP setup (recommended, two containers)

Use a Linux server with a fixed public IPv4 address, Docker Engine, Compose v2 and OpenSSL. Open the ports for your chosen mode on both the host and provider firewalls.

| Mode | HTTPS/WSS | TURN listeners | Media relay |
| --- | --- | --- | --- |
| Public IP, routed + coturn | TCP 8443 (configurable) | UDP/TCP 3478 | UDP 49152–49400 |
| Domain, Caddy + routed + coturn | TCP 443, plus TCP 80 for certificates | UDP/TCP 3478, TCP 5349 | UDP 49152–49400 |

Clone this repository. In its directory, set `PLEAT_PUBLIC_IP` to your public IPv4 in `.env`, leave `PLEAT_PUBLIC_DOMAIN` empty and use `PLEAT_PUBLIC_PORT` to override 8443. The Compose file uses `ghcr.io/xiaoxiaohai/pleat-relay:latest`. To build from this checkout, comment out its routed `image:` line and enable `build: .`. Initial image download time depends on your connection.

```sh
cp .env.example .env
vi .env
sudo ./init.sh
docker compose -f docker-compose.ip.yml up -d
docker compose -f docker-compose.ip.yml exec routed routed gateway-pin
docker compose -f docker-compose.ip.yml exec routed routed invite create
```

Privately share the complete invite URL on the first line with the Mac or Windows host administrator. In **Connection service → Own server**, paste it and compare the first 16 fingerprint characters with the server’s `gateway-pin` output. Confirm and scan the new QR code with a native phone app that supports gateway pinning.

On the server, mint a two-minute probe credential.

```sh
docker compose -f docker-compose.ip.yml exec routed routed turn-probe-cred
```

From another network, supply the public IP, the full 64-character lowercase fingerprint and the probe credentials to check HTTPS/WSS and both UDP and TCP TURN. Paste the short-lived credential at the hidden password prompt.

```sh
python3 selfcheck.py --ip PUBLIC_IP --port 8443 --gw-pin FULL_PIN --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

For administration, use `docker compose -f docker-compose.ip.yml`. Back up `.env`, `secrets/turn_secret` and the entire `pleat_state` volume. Its `gateway-tls.crt` and `gateway-tls.key` retain the gateway fingerprint across restarts and restores. If the public IP changes, stop the services, back up the volume, remove both certificate files, update the IP and restart. Issue fresh invites and rescan the host QR codes.

## Option 2 · Domain with automatic Caddy certificates (three containers)

Have a public IPv4 address, a DNS A record pointing directly to it, Docker Engine with Compose v2, and OpenSSL. Open the ports below on both the host firewall and the provider's firewall. Behind one-to-one NAT, preserve the published relay port numbers. The three-minute target assumes DNS and firewall setup are complete. Image downloads and certificate issuance can take longer.

Clone [this repository](https://github.com/xiaoxiaohai/pleat-relay) and open its directory. The default image is `ghcr.io/xiaoxiaohai/pleat-relay:latest`. If your registry has no published image yet or you prefer a local build, comment out the routed `image:` line in `docker-compose.yml` and uncomment `build: .`.

1. **Initialize the node.** Copy `.env.example` to `.env`. Set `PLEAT_PUBLIC_DOMAIN` to the DNS name alone and `PLEAT_PUBLIC_IP` to the public IPv4 address. Initialization needs Docker access and permission to set group 1000. It creates a random TURN secret and preserves it on subsequent runs.

   ```sh
   cp .env.example .env
   vi .env
   sudo ./init.sh
   ```
2. **Start the three services.** Caddy obtains the public certificate. Coturn waits until it can read that certificate.

   ```sh
   docker compose up -d
   docker compose ps
   ```
3. **Invite a computer.** Share the complete URL on the first line privately with its administrator.

   ```sh
   docker compose exec routed routed invite create
   ```

On **Mac or Windows**, open **Settings → Connection service → Own server** in a self-hosting-capable Pleat host (on Windows, **Connection service** is in the host sidebar). Paste the complete invite and confirm the displayed domain. Open **Pair phone** and scan the fresh QR code with the native iOS, Android or HarmonyOS app, including on previously paired phones. Each invite enrolls one host and expires after 15 minutes by default. Use `invite create --ttl 30m --label 'Office Mac'` for a labeled invite.

## What crosses the server

```mermaid
flowchart LR
    P[Native phone app] <-->|WSS| C[Caddy]
    H[Pleat desktop host] <-->|WSS| C
    C <-->|Routing and encrypted signaling| R[routed]
    H <-->|Direct encrypted WebRTC media| P
    H <-->|Encrypted media| T[coturn]
    T <-->|Encrypted media| P
```

The diagram shows domain mode. Caddy terminates outer HTTPS/WSS there. In IP mode, routed terminates TLS and both clients verify its gateway fingerprint. Inside the signaling tunnel the phone opens a second TLS connection to the desktop and verifies the host certificate fingerprint from pairing. The gateway forwards those TLS records. WebRTC encrypts media end to end, including on the TURN path. The node can observe route identifiers, IP addresses, connection times, sizes and service control messages. Its public TLS key cannot decrypt the inner session.

The coturn configuration blocks IPv4 and IPv6 peer ranges to guard against server-side request forgery (SSRF), including loopback, link-local, private or unique-local networks and multicast. The template, credential issuer and administrative commands are all available for inspection. See the [security model and disclosure policy](SECURITY.md).

| Public port | Purpose |
| --- | --- |
| TCP 80, 443 | Certificate issuance, HTTPS and WSS at Caddy |
| UDP and TCP 3478 | STUN/TURN listener. Clients use UDP for plain TURN |
| TCP 5349 | TURN over TLS |
| UDP 49152–49400 | Allocated relay ports, both directions |

The gateway's TCP 39876 stays on the internal Docker network. Administration uses a local Unix socket.

## Verify the relay from another network

For domain mode, mint a probe credential valid for up to two minutes. The IP mode commands are under Option 1.

```sh
docker compose exec routed routed turn-probe-cred
```

On a computer using another Internet connection, copy `selfcheck.py` and run it with Python 3. Use the returned `username` and `credential`. The probe's independent UDP peer needs a publicly reachable mapping.

```sh
python3 selfcheck.py --domain relay.example.org --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

For automation, pipe one password line to standard input, or supply the credentials through `PLEAT_TURN_USER` and `PLEAT_TURN_PASS`.

| Check | What the probe verifies |
| --- | --- |
| Gateway | Public DNS, HTTPS health (204) and rejection of an unauthenticated WebSocket registration (401) |
| Certificates | Trusted chain and hostname on HTTPS and TURN/TLS, with more than seven days left |
| Route isolation | The managed update endpoint returns 404 |
| Real relay | Both UDP and TLS clients allocate a public relay, check forbidden peers and exchange random payloads in both directions |

A passing probe checks the node from that network. To establish how a particular phone session carried media, inspect its selected ICE path during that session.

## Revoke a host, back up or roll back

```sh
docker compose exec routed routed host list
docker compose exec routed routed host list --json
docker compose exec routed routed host revoke ROUTE_ID
```

The list includes the route ID, label, status, most recent IP and signaling byte count. Revocation closes live signaling tunnels and blocks the host from reconnecting or obtaining new TURN credentials. An existing peer-to-peer media session and already-issued TURN credentials have their own lifetimes. Issue a fresh invite to readmit the host.

* **Back up.** Record the current Git revision and image digests (`docker compose images` lists the running images). Stop the services with `docker compose stop`. Securely archive `.env`, `secrets/turn_secret` and the named volumes for `pleat_state` and `caddy_data`, preserving numeric owners and permissions. With the default project name the volumes are `pleat_pleat_state` and `pleat_caddy_data`. The former contains enrollments and revocations, the latter certificate keys and the ACME account. Run `docker compose start` after the snapshot.
* **Restore.** Use the saved Compose revision and image versions on the replacement node. Restore the files and volume contents before starting the services. Keep the domain and update its DNS and the configured public IP if the address changed. Run `sudo ./init.sh`, `docker compose up -d`, `host list` and the external probe.
* **Upgrade and roll back.** Take a backup first. Pin each service to a release tag or digest for reproducible deployments. Select the new revision and image references, then run `docker compose pull && docker compose up -d`. For a source build use `docker compose up -d --build`. To roll back, return to the saved revision and image references, restore the snapshot if the state format changed, and repeat the checks. Restoring older admission data can reactivate a revoked host. Review the host list after recovery.

For a domain-mode backup, run these commands as the node administrator after stopping the services. Keep the resulting directory in encrypted storage.

```sh
umask 077
mkdir -p backups
backup=$(mktemp -d "$PWD/backups/node.XXXXXXXX")
tar -cpf "$backup/config.tar" .env secrets/turn_secret
docker run --rm -v pleat_pleat_state:/state:ro -v pleat_caddy_data:/tls:ro \
  alpine:3.22 tar -C / -cf - state tls > "$backup/volumes.tar"
echo "$backup"
```

On a fresh node, set `backup` to the transferred directory. From the matching repository checkout, restore into **empty** volumes before initialization.

```sh
umask 077
mkdir -p secrets
tar -xpf "$backup/config.tar"
docker run --rm -i -v pleat_pleat_state:/state -v pleat_caddy_data:/tls \
  alpine:3.22 tar -C / -xpf - < "$backup/volumes.tar"
```

## FAQ

### Why open the relay while keeping the five native apps proprietary?

Self-hosters control the infrastructure that enrolls hosts, routes signaling and issues TURN credentials. Publishing the gateway and relay configuration lets operators audit and run those parts themselves. Pleat distributes the two desktop hosts and three mobile controllers as proprietary products. The phone authenticates the desktop's inner end-to-end TLS connection against the fingerprint obtained during pairing. The gateway forwards encrypted records and coturn forwards encrypted WebRTC packets. An operator can observe connection metadata, but cannot read screen content, keystrokes or clipboard data from this traffic. Endpoint software remains part of the user's trust boundary. [Security model](SECURITY.md)

### What if Nginx, Caddy or Traefik already owns ports 80 and 443?

Keep the existing HTTPS listener. The two-service example publishes the gateway on loopback, passes WebSockets through the host proxy and lets coturn reload the host certificate after renewal. [External proxy example](examples/external-proxy/)

### What if my VPS blocks inbound 80 and 443?

Use a permitted HTTPS port such as 8443 and issue certificates with DNS-01. The guide covers Cloudflare and Alibaba Cloud DNS, the full invitation URL and the TURN ports that still need to be reachable. Check your provider's service and filing requirements. [Non-443 and DNS-01 guide](examples/non-443-dns01/)

### Can I run the gateway under systemd without Docker?

Starting with v0.1.1, download `routed-linux-amd64.tar.gz` (x86-64) or `routed-linux-arm64.tar.gz` (AArch64) and `SHA256SUMS` from the same release. Run `sha256sum --ignore-missing -c SHA256SUMS` in that directory and confirm that your archive reports `OK`. Extract it and install `routed` as `/usr/local/bin/routed`. [GitHub Releases](https://github.com/xiaoxiaohai/pleat-relay/releases)

The sample unit listens on loopback and stores enrollments in `/var/lib/pleat-routed`. In `/etc/pleat/routed.env` set `PLEAT_PUBLIC_DOMAIN` and `PLEAT_PUBLIC_IP`. Store 32 random bytes as 64 hex digits in `/etc/pleat/turn_secret` (root-only) and configure the same secret in coturn. Install the unit in `/etc/systemd/system/`, run `sudo systemctl daemon-reload && sudo systemctl enable --now routed`, then `sudo routed invite create`. Supply an HTTPS/WSS reverse proxy and coturn separately. [systemd unit](examples/systemd/routed.service) · [Proxy and ports](examples/external-proxy/)

## What is open source?

This repository contains the Go gateway (`routed`), Compose deployment files, relay configuration and external probe under the [GNU Affero General Public License v3](LICENSE). Upstream components such as Caddy and coturn retain their own licenses. The Mac and Windows hosts, native iPhone, Android and HarmonyOS controllers, and Pleat's managed nodes and update channels are proprietary and released separately. Host enrollment requires a host version offering the custom-server setting. Client downloads and product information are available at [pleatdesk.com](https://pleatdesk.com).

Run `go test -race ./...` and `go build ./...` from the repository root to try the gateway locally. Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).
