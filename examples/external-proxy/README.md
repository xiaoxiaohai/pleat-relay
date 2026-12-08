# Use an existing HTTPS proxy

Use this stack when Nginx, Caddy or Traefik already serves HTTPS on the Linux host. The proxy keeps its existing listeners and certificates. This Compose file starts two services. Only the host can reach the published gateway at `127.0.0.1:39876`. Phones and computers reach coturn directly on UDP/TCP 3478, TCP 5349 and UDP 49152–49400. Open those TURN ports in the host and provider firewalls.

## Prepare the node

Run commands from the repository root. Create a DNS-only A record for the relay name. Copy `.env.example` to `.env` if setting up a new node, then set `PLEAT_PUBLIC_DOMAIN` to the bare hostname and `PLEAT_PUBLIC_IP` to the public IPv4 address. Define this shell function to select the standalone example for every command.

```sh
relay() {
  docker compose --env-file .env -f examples/external-proxy/docker-compose.external-proxy.yml "$@"
}
```

Both services need the same TURN secret. An existing installation can reuse `secrets/turn_secret` and its `pleat_pleat_state` volume. On a fresh node, initialize the secret once, as root, from the repository root.

```sh
sudo sh -eu <<'SH'
umask 077
mkdir -p secrets
if [ ! -f secrets/turn_secret ]; then
    tmp=$(mktemp secrets/.turn.XXXXXX)
    trap 'rm -f "$tmp"' EXIT
    openssl rand -hex 32 > "$tmp"
    chgrp 1000 "$tmp"
    chmod 0440 "$tmp"
    ln "$tmp" secrets/turn_secret
fi
SH
```

Provide the full public certificate chain and matching private key for the relay hostname. By default the container reads `fullchain.pem` and `privkey.pem` from a read-only mount of `/etc/pleat/turn-tls`. Copy only this hostname's files to that directory with a certificate deploy hook. Give container UID/GID 1000 traversal permission on the directory and read permission on both files (for example, directory `root:1000` mode 0750, key `root:1000` mode 0640). To use a different directory, set `PLEAT_CERT_DIR` in `.env`.

```sh
# Run on first installation and from the deploy hook for this hostname.
lineage=/etc/letsencrypt/live/relay.example.org
sudo install -d -o root -g 1000 -m 0750 /etc/pleat/turn-tls
sudo install -o root -g 1000 -m 0640 "$lineage/fullchain.pem" "$lineage/privkey.pem" /etc/pleat/turn-tls/
```

For a dedicated Certbot tree, these settings preserve Certbot's relative links from `live/` into `archive/`. Grant GID 1000 traversal on the relevant directories and read access to the current and renewed key. Mounting the entire tree exposes every file the service user can read there. On a shared proxy, use the per-host copy above.

```dotenv
PLEAT_CERT_DIR=/etc/letsencrypt
TURN_CERT_FILE=/certs/live/relay.example.org/fullchain.pem
TURN_KEY_FILE=/certs/live/relay.example.org/privkey.pem
```

## Route HTTPS and WSS

For Nginx, install [the example virtual host](nginx-vhost.conf.example) in the existing server's `http` context, replacing its domain and certificate paths. Run `sudo nginx -t && sudo systemctl reload nginx`.

For host Caddy, the equivalent site block is:

```caddyfile
relay.example.org {
    handle /r/* {
        reverse_proxy 127.0.0.1:39876 {
            header_up X-Real-IP {remote_host}
        }
    }
    handle {
        respond 404
    }
}
```

For host Traefik, configure a TLS HTTP router on the existing HTTPS entry point matching ``Host(`relay.example.org`) && PathPrefix(`/r/`)``, with a load-balancer server URL of `http://127.0.0.1:39876`. Preserve the path and WebSocket upgrade. Ensure the edge replaces any client-supplied `X-Real-IP` with the peer address or strips it. A proxy running in a separate container needs host networking on Linux to use the loopback upstream shown here.

## Start, verify and renew

```sh
relay config --quiet
relay up -d
relay ps
curl -sS -o /dev/null -w '%{http_code}\n' https://relay.example.org/r/health
relay exec routed routed invite create
```

Health returns 204. From a different network run the [TURN probe](../../README.md#verify-the-relay-from-another-network) with credentials from `relay exec routed routed turn-probe-cred`.

After both certificate files have been renewed and their permissions restored, run `relay kill -s SIGUSR2 coturn`. Coturn runs as PID 1, so it reopens the certificate and key in place. In an automated renewal hook, use the full Compose command with absolute paths to the root `.env` and this Compose file. Reload the existing HTTPS proxy according to its own renewal procedure. Check the served TURN certificate with `openssl s_client -connect relay.example.org:5349 -servername relay.example.org </dev/null 2>/dev/null | openssl x509 -noout -serial -enddate`.
