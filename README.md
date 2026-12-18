<div align="center">

# Pleat Relay

*Control any single macOS/Windows app window from your phone — with your own 2-minute, zero-domain self-hosted relay.*

[![AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](https://github.com/xiaoxiaohai/pleat-relay/blob/main/LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/xiaoxiaohai/pleat-relay/ci.yml?branch=main&label=CI)](https://github.com/xiaoxiaohai/pleat-relay/actions/workflows/ci.yml)
[![Latest Release](https://img.shields.io/github/v/release/xiaoxiaohai/pleat-relay?label=release)](https://github.com/xiaoxiaohai/pleat-relay/releases/latest)
[![GHCR Container Image](https://img.shields.io/static/v1?label=GHCR&message=xiaoxiaohai/pleat-relay&color=blue)](https://ghcr.io/xiaoxiaohai/pleat-relay)
[![Website](https://img.shields.io/badge/website-pleatdesk.com-0f766e)](https://pleatdesk.com)

**English** · [简体中文](README.zh-CN.md)

[Why Pleat?](#why-pleat) · [Get Pleat](#get-pleat-apps) · [Quick Start](#option-1--two-minute-public-ip-setup-recommended-two-containers) · [Architecture](#what-crosses-the-server) · [FAQ](#faq)

<br>

![Pleat — Control a Mac window natively from your phone](assets/hero.png)

</div>

**Pleat** lets you control a single application window on a remote macOS or Windows computer from your phone. **Pleat Relay** is its official open-source self-hosted signaling gateway and WebRTC relay kit. Like RustDesk Server, it lets you run the rendezvous and relay infrastructure on your own Linux box: media flows directly peer-to-peer whenever the two networks can reach each other, and falls back to your `coturn` server only when needed.

## Why Pleat?

* **Single-window focus built for portrait phones.** Stop pinching and panning a 4K desktop into microscopic text. Pleat streams one chosen app window at a time and adapts resizable windows to your phone's proportions, paired with native trackpad gestures, desktop shortcuts, clipboard sync, file transfer and voice input.
* **High-frame clarity with direct P2P first.** Switch dynamically across 1K / 2K / 4K and 30 / 60 fps. Pleat prioritizes direct WebRTC peer-to-peer paths over physical network interfaces and routes through your self-hosted `coturn` relay only when NAT traversal requires it.
* **Two-minute public IP setup — no domain, no 80/443.** Bring up your own node as easily as RustDesk Server: `routed` automatically generates an IP-SAN self-signed TLS certificate and a pinned `gwpin` gateway fingerprint. Domain + Caddy automatic TLS and existing Nginx/Caddy/Traefik reverse proxy modes remain first-class options.
* **Zero manual phone config; official and self-hosted side by side.** Once a computer joins your relay, scan its fresh QR code from your phone — no server hostnames or secrets to type on mobile. One phone can seamlessly manage computers on Pleat's official service alongside multiple self-hosted computers.
* **End-to-end encrypted with an auditable security base.** The phone establishes an inner TLS session directly with the desktop and verifies its paired host certificate fingerprint, so the relay forwards ciphertext only and cannot view screen content. Includes IPv4/IPv6 anti-SSRF deny rules, single-use URL-fragment invitations, instant host revocation and `selfcheck.py` external bidirectional relay verification.

## Get Pleat apps

Pleat Relay is the open-source server infrastructure. To connect your devices, install the native Pleat host on your computer and the native controller on your phone.

| Platform | Role | Download & notes |
| --- | --- | --- |
| **macOS** | Desktop host | [pleatdesk.com](https://pleatdesk.com) · Apple Silicon (macOS 14+), Developer ID signed & Apple notarized |
| **Windows** | Desktop host | [pleatdesk.com](https://pleatdesk.com) · Windows 10 / 11 (x64) |
| **iOS / iPadOS** | Mobile controller | [App Store](https://apps.apple.com/app/id6839057122) · Native iPhone & iPad app (iOS / iPadOS 16+) |
| **Android** | Mobile controller | [pleatdesk.com](https://pleatdesk.com) · Official downloads & release notes (Android 10+) |
| **HarmonyOS** | Mobile controller | [pleatdesk.com](https://pleatdesk.com) · Official downloads & release notes |

> **Open vs. proprietary boundary:** The Go signaling gateway (`routed`), Compose stacks, `coturn` configuration and external probe in this repository are licensed under [AGPL-3.0](LICENSE). The five native apps and Pleat's managed cloud nodes are proprietary and distributed separately. See [What is open source?](#what-is-open-source) and [SECURITY.md](SECURITY.md) for the exact trust boundary.

---

## Deployment options at a glance

Use a Linux server with a fixed public IPv4 address, Docker Engine, Compose v2 and OpenSSL. Open the ports for your chosen mode on both the host firewall and your cloud provider's security group.

| Mode | Containers | HTTPS/WSS | TURN listeners | Media relay | Best for |
| --- | --- | --- | --- | --- | --- |
| **Public IP** (`docker-compose.ip.yml`) | `routed` + `coturn` | TCP 8443 (configurable) | UDP/TCP 3478 | UDP 49152–49400 | Fastest setup; no domain or 80/443 required |
| **Domain + Caddy** (`docker-compose.yml`) | `caddy` + `routed` + `coturn` | TCP 443, plus TCP 80 for ACME | UDP/TCP 3478, TCP 5349 | UDP 49152–49400 | Public CA certificates and TURN/TLS (5349) |
| **Existing reverse proxy** | `routed` + `coturn` | Host Nginx / Caddy / Traefik | UDP/TCP 3478, TCP 5349 | UDP 49152–49400 | Servers where 80/443 are already in use ([guide](examples/external-proxy/)) |
| **Non-443 + DNS-01** | `caddy` + `routed` + `coturn` | TCP 8443 (configurable) | UDP/TCP 3478, TCP 5349 | UDP 49152–49400 | Domain TLS when 80/443 are blocked ([guide](examples/non-443-dns01/)) |
| **No Docker (systemd)** | Static binary + proxy + `coturn` | Host proxy | UDP/TCP 3478, TCP 5349 | UDP 49152–49400 | Bare-metal Linux hosts ([Releases](https://github.com/xiaoxiaohai/pleat-relay/releases)) |

---

## Option 1 · Two-minute public IP setup (recommended, two containers)

Clone [this repository](https://github.com/xiaoxiaohai/pleat-relay). In its directory, set `PLEAT_PUBLIC_IP` to your public IPv4 in `.env`, leave `PLEAT_PUBLIC_DOMAIN` empty and optionally set `PLEAT_PUBLIC_PORT` to override `8443`. The Compose file pulls `ghcr.io/xiaoxiaohai/pleat-relay:latest`; to build locally from source, comment out the `image:` line under `routed` and uncomment `build: .`.

```sh
cp .env.example .env
vi .env
sudo ./init.sh
docker compose -f docker-compose.ip.yml up -d
docker compose -f docker-compose.ip.yml exec routed routed gateway-pin
docker compose -f docker-compose.ip.yml exec routed routed invite create
```

Privately share the complete invite URL on the first line with the Mac or Windows host administrator. In **Settings → Connection service → Own server** (on Windows, **Connection service** is in the host sidebar), paste the invite and verify the first 16 fingerprint characters against the server's `gateway-pin` output. Confirm, then open **Pair phone** and scan the new QR code with a native phone app that supports gateway pinning.

### Verify the public IP node from another network

Mint a short-lived (two-minute) probe credential on the server:

```sh
docker compose -f docker-compose.ip.yml exec routed routed turn-probe-cred
```

From a machine on a different Internet connection, run `selfcheck.py` with your public IP, full 64-character lowercase `gateway-pin` and probe credentials. Paste the password at the hidden prompt (`--turn-pass-stdin`), or pass `PLEAT_TURN_USER` and `PLEAT_TURN_PASS` via environment variables to keep credentials out of shell history and process lists:

```sh
python3 selfcheck.py --ip PUBLIC_IP --port 8443 --gw-pin FULL_PIN --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

### IP-mode administration and backups

Use `docker compose -f docker-compose.ip.yml` for administrative commands. Back up `.env`, `secrets/turn_secret` and the entire `pleat_state` volume — its `gateway-tls.crt` and `gateway-tls.key` preserve the gateway fingerprint across restarts and restores. If the server's public IP changes, stop the services, back up the volume, remove both certificate files, update `PLEAT_PUBLIC_IP`, restart, issue fresh invites and rescan host QR codes.

---

## Option 2 · Domain with automatic Caddy certificates (three containers)

Have a public IPv4 address, a DNS A record pointing directly to it, Docker Engine with Compose v2 and OpenSSL. Open the domain-mode ports from the table above on both the host firewall and your provider's firewall. Behind one-to-one NAT, preserve the published relay port numbers.

Clone [this repository](https://github.com/xiaoxiaohai/pleat-relay) and enter its root directory. The default image is `ghcr.io/xiaoxiaohai/pleat-relay:latest`. To build from source, comment out the `image:` line under `routed` in `docker-compose.yml` and uncomment `build: .`.

1. **Initialize the node.** Copy `.env.example` to `.env`. Set `PLEAT_PUBLIC_DOMAIN` to the bare DNS name and `PLEAT_PUBLIC_IP` to the public IPv4 address. Initialization requires Docker access and permission to set group `1000`; it creates a random TURN secret and preserves it on re-runs.

   ```sh
   cp .env.example .env
   vi .env
   sudo ./init.sh
   ```

2. **Start the three services.** Caddy obtains the public certificate and `coturn` waits until it can read that certificate.

   ```sh
   docker compose up -d
   docker compose ps
   ```

3. **Invite a computer.** Share the complete URL on the first line privately with its administrator.

   ```sh
   docker compose exec routed routed invite create
   ```

On **Mac or Windows**, open **Settings → Connection service → Own server** in a self-hosting-capable Pleat host. Paste the complete invite URL and confirm the displayed domain. Open **Pair phone** and scan the fresh QR code with the native iOS, Android or HarmonyOS app (previously paired phones must scan the new code as well). Each invite enrolls one host and expires after 15 minutes by default. Use `invite create --ttl 30m --label 'Office Mac'` for a custom TTL and label.

---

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

The diagram shows domain mode, where Caddy terminates outer HTTPS/WSS. In public IP mode, `routed` terminates TLS directly and both clients verify its pinned gateway fingerprint. Inside the signaling tunnel, the phone opens a **second, inner TLS connection** to the desktop and verifies the host certificate fingerprint captured during QR pairing. The gateway forwards those inner TLS records verbatim, and WebRTC encrypts all media end to end — including on the `coturn` path. The server operator can observe route identifiers, IP addresses, connection times, byte counts and service control messages, but the server's TLS key cannot decrypt the inner session, screen content, keystrokes or clipboard.

The `coturn` configuration blocks IPv4 and IPv6 peer ranges to prevent server-side request forgery (SSRF), including loopback, link-local, carrier-grade NAT, private/unique-local networks and multicast. Every template, credential issuer and administrative command is open for inspection. See [SECURITY.md](SECURITY.md) for the full security model and disclosure policy.

| Public port (domain mode) | Purpose |
| --- | --- |
| TCP 80, 443 | Certificate issuance, HTTPS and WSS at Caddy |
| UDP and TCP 3478 | STUN/TURN listener (clients use UDP for plain TURN) |
| TCP 5349 | TURN over TLS |
| UDP 49152–49400 | Allocated bidirectional media relay ports |

The gateway's TCP `39876` stays on the internal Docker network. Administrative CLI commands talk to `routed` over a local root/group-restricted Unix socket.

---

## Verify the relay from another network

The commands below apply to domain mode (see [Option 1](#verify-the-public-ip-node-from-another-network) for public IP mode). First, mint a probe credential valid for up to two minutes on the server:

```sh
docker compose exec routed routed turn-probe-cred
```

Copy `selfcheck.py` to a computer on a different Internet connection (whose independent UDP socket can receive a public mapping) and run it with Python 3:

```sh
python3 selfcheck.py --domain relay.example.org --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

For non-interactive automation, pipe a single password line to stdin or pass credentials via `PLEAT_TURN_USER` and `PLEAT_TURN_PASS` environment variables:

```sh
PLEAT_TURN_USER='EXP:selfcheck' PLEAT_TURN_PASS='...' python3 selfcheck.py --domain relay.example.org
```

| Check | What the probe verifies |
| --- | --- |
| **Gateway** | Public DNS, HTTPS health (`204`) and rejection of unauthenticated WebSocket registration (`401`) |
| **Certificates** | Trusted chain and hostname on HTTPS and TURN/TLS, with more than seven days remaining |
| **Route isolation** | Managed update endpoint (`/r/update`) returns `404` |
| **Real relay** | Both UDP and TLS clients allocate a public relay, confirm forbidden peers are rejected and exchange random payloads bidirectionally |

A passing probe verifies reachability from that network. To confirm whether a specific phone session carried media directly or via TURN, inspect the session's selected ICE path.

---

## Revoke a host, back up or roll back

```sh
docker compose exec routed routed host list
docker compose exec routed routed host list --json
docker compose exec routed routed host revoke ROUTE_ID
```

`host list` reports each host's route ID, label, status, most recent IP and signaling byte count. Revocation immediately closes active signaling tunnels and blocks the host from reconnecting or obtaining fresh TURN credentials. Existing peer-to-peer media sessions and already-issued TURN credentials follow their own lifetimes. Issue a new invite to readmit a revoked host.

* **Back up.** Record the Git revision and running image digests (`docker compose images`). Stop services (`docker compose stop`) and securely archive `.env`, `secrets/turn_secret` and the named volumes `pleat_pleat_state` (enrollments and revocations) and `pleat_caddy_data` (certificate keys and ACME account), preserving numeric owners and permissions. Resume with `docker compose start`.
* **Restore.** Use the matching Compose revision and image digests on the target node. Restore files and volume contents into empty volumes before initialization. Keep the domain and update DNS / `PLEAT_PUBLIC_IP` if the address changed, then run `sudo ./init.sh`, `docker compose up -d`, `host list` and the external probe.
* **Upgrade and roll back.** Back up first and pin image tags or digests in production. Pull and recreate (`docker compose pull && docker compose up -d`, or `docker compose up -d --build` for source builds). To roll back, restore the previous revision, image references and snapshot if state changed, then review `host list` (restoring an older snapshot can reactivate previously revoked hosts).

Domain-mode backup example (run as administrator after `docker compose stop`; store the resulting directory encrypted):

```sh
umask 077
mkdir -p backups
backup=$(mktemp -d "$PWD/backups/node.XXXXXXXX")
tar -cpf "$backup/config.tar" .env secrets/turn_secret
docker run --rm -v pleat_pleat_state:/state:ro -v pleat_caddy_data:/tls:ro \
  alpine:3.22 tar -C / -cf - state tls > "$backup/volumes.tar"
echo "$backup"
```

Restore on a fresh node (set `backup` to the transferred directory, from the matching checkout, into **empty** volumes before running `init.sh`):

```sh
umask 077
mkdir -p secrets
tar -xpf "$backup/config.tar"
docker run --rm -i -v pleat_pleat_state:/state -v pleat_caddy_data:/tls \
  alpine:3.22 tar -C / -xpf - < "$backup/volumes.tar"
```

---

## FAQ

### General, Security & Troubleshooting

#### Is it safe to share a self-hosted invite link? Can strangers see my computer or freeload on my bandwidth?

* **It’s safe to open the server address or a used or expired invite link.** The join page contains no private data. Visitors can’t see your computer, and unregistered devices can’t obtain relay credentials or use your server’s bandwidth to relay traffic.
* **Send an active, unused invite link privately.** Send the full link only to yourself or someone you trust. Whoever redeems it first, before it expires, can register one computer on your server. Each invite code is generated with 256 bits of randomness, works once, and expires after 15 minutes by default. The administrator can revoke access for any one computer at any time.
* **Computers are isolated, and sessions are encrypted end to end.** Registered computers can’t see one another. Screen content, keyboard and mouse input, and clipboard data are encrypted directly between your phone and computer. The server forwards only ciphertext.

#### Can one self-hosted server be shared by multiple computers, family members, or teammates?

Yes. A single self-hosted server easily supports multiple computers and multiple users. Just generate one single-use invite per computer, and have each user scan their own computer's QR code to pair. Computers and users stay completely isolated and invisible to each other. The server admin can revoke any individual computer's access at any time without affecting anyone else.

#### What server specs and bandwidth do I need?

A **1 vCPU, 1 GB RAM** Linux server is enough to run smoothly. Idle computers consume almost no traffic, and whenever your phone and computer can connect directly, screen streams bypass the server and use zero server bandwidth. When cross-network sessions relay through your server, each active stream uses roughly **2–6 Mbps** depending on resolution and motion:

* **5 Mbps** smoothly handles about **1 concurrent stream**;
* **50–100 Mbps** comfortably supports about **10–20 concurrent streams**.

#### Why aren't ports 80/443 enough — why do I also need to open 3478 and 49152–49400?

Connecting to the server and relaying live video use different channels. The web port handles joining the server and helping your phone and computer find each other, while cross-network screen streaming uses port `3478` to establish the relay path and `UDP 49152–49400` to carry the live media stream. If only web ports are open, devices appear online but remote viewing will hang on a black screen or time out.

Open these inbound ports in both your **cloud firewall / security group** and your **host firewall**:

* **Public IP mode:** `TCP 8443` (or your custom port), `UDP/TCP 3478`, `UDP 49152–49400`
* **Domain mode:** `TCP 80`, `TCP 443`, `UDP/TCP 3478`, `TCP 5349`, `UDP 49152–49400`

#### What is the difference between Public IP mode and Domain mode? Why is a Public IP invite link longer?

* **Public IP mode:** Requires no domain name, DNS setup, or filing — you can be up and running in two minutes. Because there is no public domain certificate, the invite URL includes a tamper-proof **security code** so the app can verify your server's identity, making the link longer. Opening it in a browser for the first time also shows a self-signed certificate confirmation prompt.
* **Domain mode:** Binding your own domain enables automatic trusted certificates, so no security code is needed in the link — the invite URL is much shorter and opens without browser certificate warnings.

#### How does a self-hosted server differ from the official service? Can I switch back anytime?

* **Official service:** Ready out of the box with zero maintenance, providing multi-region automatic routing, **cloud voice input**, and automatic updates.
* **Self-hosted server:** All connection and relay traffic stays exclusively on your own server. It does not include **cloud voice input** or automatic updates (you can still update the apps anytime from the official website or app stores).

Both desktop and mobile apps let you switch back to the official service with one click anytime and remember the servers you have already joined.

#### After switching my computer to a self-hosted server, does my phone need to scan the QR code again?

Not every time. A previously paired phone automatically discovers self-hosted servers it has already trusted before. You only need to scan your computer's QR code once when connecting to a **brand-new self-hosted server** for the first time, or after that device's authorization has been **revoked**.

#### Quick troubleshooting: can't connect, black screen, or voice/clicks not responding?

Check these three most common causes first:

1. **Cloud server firewall ports:** Verify that both your cloud security group and host firewall allow the required inbound ports — especially **`UDP 3478`** and **`UDP 49152–49400`** (blocked UDP ports are the #1 cause of black screens and timeouts).
2. **Mac System Settings permissions:** Open **System Settings → Privacy & Security** and make sure Pleat is enabled under both **Screen Recording** (missing this causes a black screen) and **Accessibility** (missing this causes view-only / unresponsive clicks).
3. **Phone network and microphone permissions:** Check that your phone's network or VPN isn't blocking the connection, and enable **Microphone** permission for Pleat in phone settings. Note that self-hosted servers do not include cloud voice input — use your phone keyboard's built-in system voice dictation instead.

### Advanced Deployment & Open-Source Scope

#### Why open the relay while keeping the five native apps proprietary?

Self-hosters operate the infrastructure that enrolls hosts, routes connections, and issues relay credentials. Publishing the gateway source and relay configuration lets operators audit and run those components themselves. Pleat distributes the two desktop hosts and three mobile controllers as proprietary products. Inside the tunnel, the phone authenticates the desktop's inner end-to-end encrypted certificate against the fingerprint obtained during pairing, and `coturn` forwards encrypted packets. Operators see connection metadata, never screen content, keystrokes, or clipboard data. Endpoint software remains part of the user's trust boundary. ([Security model](SECURITY.md))

#### What if Nginx, Caddy or Traefik already owns ports 80 and 443?

Keep your existing HTTPS listener. The two-service example binds `routed` to loopback (`127.0.0.1:39876`), proxies `/r/*` WebSockets through your host proxy and lets `coturn` reload the host certificate after renewal. ([External proxy example](examples/external-proxy/))

#### What if my VPS blocks inbound 80 and 443?

Either use [Option 1 (public IP mode)](#option-1--two-minute-public-ip-setup-recommended-two-containers) with no domain at all, or serve a permitted HTTPS port such as `8443` with DNS-01 certificates. The guide covers Cloudflare and Alibaba Cloud DNS, full invitation URLs and required relay ports. Check your provider's service and filing rules. ([Non-443 and DNS-01 guide](examples/non-443-dns01/))

#### Can I run the gateway under systemd without Docker?

Starting with `v0.1.1`, download `routed-linux-amd64.tar.gz` (x86-64) or `routed-linux-arm64.tar.gz` (AArch64) along with `SHA256SUMS` from [GitHub Releases](https://github.com/xiaoxiaohai/pleat-relay/releases). Verify with `sha256sum --ignore-missing -c SHA256SUMS` (confirm `OK`), extract and install `routed` to `/usr/local/bin/routed`.

The sample unit listens on loopback and stores enrollments in `/var/lib/pleat-routed`. Set `PLEAT_PUBLIC_DOMAIN` and `PLEAT_PUBLIC_IP` in `/etc/pleat/routed.env`, write 32 random bytes (64 hex chars) to root-only `/etc/pleat/turn_secret` and configure the same secret in `coturn`. Install the unit into `/etc/systemd/system/`, run `sudo systemctl daemon-reload && sudo systemctl enable --now routed`, then run `sudo routed invite create`. Supply an HTTPS/WSS reverse proxy and `coturn` separately. ([systemd unit](examples/systemd/routed.service) · [Proxy and ports](examples/external-proxy/))

---

## What is open source?

This repository contains the Go signaling gateway (`routed`), Docker Compose deployment files, `coturn` relay configuration and external probe (`selfcheck.py`) under the [GNU Affero General Public License v3](LICENSE). Upstream components such as Caddy and coturn retain their own licenses. The macOS and Windows hosts, native iPhone/iPad, Android and HarmonyOS controllers, and Pleat's managed cloud nodes and update channels are proprietary and released separately. Self-hosted enrollment requires a desktop host version with the **Connection service → Own server** setting. Product information and client downloads are available at [pleatdesk.com](https://pleatdesk.com).

Run `go test -race ./...` and `go build ./...` from the repository root to build and test the gateway locally. Contributions are welcome — see [CONTRIBUTING.md](CONTRIBUTING.md).
