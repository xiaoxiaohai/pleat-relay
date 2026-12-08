# HTTPS on 8443 with DNS-01

国内轻量云可先确认服务商允许的端口与备案要求。若允许使用 8443，可按下文在仓库根目录用 Compose 2.24.4 及以上版本部署。域名 A 记录直接指向公网 IPv4，安全组和防火墙放通 TCP 8443、3478、5349 以及 UDP 3478、49152–49400。

在 `.env` 填写纯域名和公网 IP。在仓库根目录创建权限为 `0600` 的 `.env.dns01`，仅在该文件中填写所选 DNS 服务商的凭据。使用 Cloudflare 时填写 `CF_API_TOKEN`。使用阿里云 DNS 时将示例 Caddyfile 中的 Cloudflare 指令替换成注释内的 `dns alidns` 配置块，并在 `.env.dns01` 填写 `ALIYUN_ACCESS_KEY_ID` 和 `ALIYUN_ACCESS_KEY_SECRET`。下方第 3 步的命令会启动服务并生成含端口的完整邀请。将其粘贴到 Mac 或 Windows 主机，确认域名及端口后用手机重新扫码。

This example is for a Linux VPS where inbound TCP 80 and 443 are unavailable. Caddy serves HTTPS/WSS on TCP 8443. It proves control over the hostname by creating a temporary DNS TXT record for issuance and renewal. The same certificate serves TURN/TLS on 5349. Confirm with your provider that the chosen port and service are permitted, including any applicable mainland China filing requirements.

Run these commands from the repository root with Docker Compose **2.24.4+**. The override replaces Caddy's published ports. Create a DNS-only A record pointing to the public IPv4 address. Open TCP 8443, TCP/UDP 3478, TCP 5349 and UDP 49152–49400 at the host and provider. Allow outbound DNS and HTTPS to the DNS provider and certificate authority. [Compose merge rules](https://docs.docker.com/reference/compose-file/merge/#replace-value)

1. Copy `.env.example` to `.env` on a fresh node. Set `PLEAT_PUBLIC_DOMAIN=relay.example.org` (hostname only) and `PLEAT_PUBLIC_IP` to the public address. Restrict `.env` to its owner with `chmod 600 .env`. The override passes `relay.example.org:8443` to the gateway for invitations and the bare hostname to Caddy and coturn.
2. Select your authoritative DNS provider. The example builds Caddy with both provider modules. Create `.env.dns01` in the repository root with `(umask 077 && touch .env.dns01) && chmod 600 .env.dns01`. Edit this file with the credentials for the selected provider. Only Caddy reads it.
   * **Cloudflare** is selected in [the Caddyfile](Caddyfile.dns01.example). Set `CF_API_TOKEN` in `.env.dns01` to a token scoped to this zone with Zone Read and DNS Edit permissions. [Cloudflare module](https://github.com/caddy-dns/cloudflare)
   * **Alibaba Cloud DNS** uses the alternative block in the same file. Replace the Cloudflare directive with the uncommented `dns alidns` block. Set `ALIYUN_ACCESS_KEY_ID` and `ALIYUN_ACCESS_KEY_SECRET` in `.env.dns01` for a RAM identity that can look up the zone and create, update and delete its challenge records. [AliDNS module](https://github.com/caddy-dns/alidns)
3. Initialize the secret and named volumes using the root script. Then select **both** Compose files to build and run the DNS-enabled image. The override shares the existing Caddy data volume with coturn, which picks up renewed certificates automatically.

   ```sh
   sudo ./init.sh
   relay() {
     docker compose -f docker-compose.yml -f examples/non-443-dns01/docker-compose.dns01.yml "$@"
   }
   relay config --quiet
   relay up -d --build
   relay exec routed routed invite create
   ```

The invite has the form `https://<domain>:8443/#invite=...`. Paste the **complete** first line into the Mac or Windows host's custom-server setting, confirm the host and port, then scan a fresh pairing QR code in the mobile app. The invite is for the desktop app. It is single-use and expires after 15 minutes by default.

Verify that `curl -sS -o /dev/null -w '%{http_code}\n' https://relay.example.org:8443/r/health` returns 204. Obtain a short-lived probe credential with `relay exec routed routed turn-probe-cred`. From another network run `python3 selfcheck.py --domain relay.example.org:8443 --turn-user 'EXP:selfcheck' --turn-pass-stdin` with the issued values. The port suffix applies to HTTPS/WSS only. The probe still tests TURN on 3478 and 5349.
