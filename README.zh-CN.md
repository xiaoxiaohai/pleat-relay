# Pleat Relay

[![AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](https://github.com/xiaoxiaohai/pleat-relay/blob/main/LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/xiaoxiaohai/pleat-relay/ci.yml?branch=main&label=CI)](https://github.com/xiaoxiaohai/pleat-relay/actions/workflows/ci.yml)
[![Latest Release](https://img.shields.io/github/v/release/xiaoxiaohai/pleat-relay?label=release)](https://github.com/xiaoxiaohai/pleat-relay/releases/latest)
[![GHCR Container Image](https://img.shields.io/static/v1?label=GHCR&message=xiaoxiaohai/pleat-relay&color=blue)](https://ghcr.io/xiaoxiaohai/pleat-relay)

[English](README.md)

Pleat 让手机在异地遥控电脑上的单个窗口。Pleat Relay 是官方开源的自托管信令网关与 WebRTC 中继套件。与 RustDesk Server 类似，你可以自己运行连接双方所需的信令和中继服务。手机与电脑能打通直连时，媒体直接传输，需要中继时才经过自己的 coturn。

## 方式一 · 纯公网 IP 两分钟部署（推荐，两个容器）

准备一台有固定公网 IPv4 的 Linux 服务器，安装 Docker Engine、Compose v2 和 OpenSSL。在安全组及防火墙放通所选模式的端口。

| 模式 | HTTPS/WSS | TURN 客户端 | 媒体中继 |
| --- | --- | --- | --- |
| 公网 IP，routed + coturn | TCP 8443（可改） | UDP/TCP 3478 | UDP 49152–49400 |
| 域名，Caddy + routed + coturn | TCP 443，另开 TCP 80 签发证书 | UDP/TCP 3478、TCP 5349 | UDP 49152–49400 |

在项目目录将公网 IPv4 填入 `PLEAT_PUBLIC_IP`，留空 `PLEAT_PUBLIC_DOMAIN`。`PLEAT_PUBLIC_PORT` 默认为 8443。默认使用 `ghcr.io/xiaoxiaohai/pleat-relay:latest`。如需从当前源码构建，可注释纯 IP Compose 文件中的 routed `image:` 行并启用 `build: .`。首次下载镜像的时间取决于网络。

```sh
cp .env.example .env
vi .env
sudo ./init.sh
docker compose -f docker-compose.ip.yml up -d
docker compose -f docker-compose.ip.yml exec routed routed gateway-pin
docker compose -f docker-compose.ip.yml exec routed routed invite create
```

把第一行完整邀请链接私下交给 Mac 或 Windows 主机管理员。在「连接服务 → 自己的服务器」粘贴邀请，对照服务端 `gateway-pin` 输出核对前 16 位指纹，确认后用支持网关指纹的原生手机 App 扫描新二维码。

在服务器上签发两分钟探测凭据。

```sh
docker compose -f docker-compose.ip.yml exec routed routed turn-probe-cred
```

在另一网络的电脑上填入实际公网 IP、完整的 64 位小写指纹和探测凭据，检查 HTTPS/WSS 及 UDP/TCP 3478。在提示处粘贴短效口令，输入时终端会隐藏字符。

```sh
python3 selfcheck.py --ip PUBLIC_IP --port 8443 --gw-pin FULL_PIN --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

运维命令使用 `docker compose -f docker-compose.ip.yml`。备份 `.env`、`secrets/turn_secret` 及整个 `pleat_state` 卷，卷中的 `gateway-tls.crt` 和 `gateway-tls.key` 可在重启和恢复后保持指纹。公网 IP 变更时，先停机备份，再移除这两个文件，更新 IP 后启动，重新签发邀请并让手机扫码。

## 方式二 · 域名与 Caddy 自动证书（三个容器）

准备公网 IPv4、直接指向它的域名 A 记录、Docker Engine、Compose v2 和 OpenSSL。在云安全组及主机防火墙上放通下表端口。使用一对一公网 NAT 时，内外网的中继端口号须保持一致。三分钟从域名和防火墙就绪后算起，首次拉取镜像和签发证书的时间取决于网络。

克隆[本仓库](https://github.com/xiaoxiaohai/pleat-relay)，进入仓库根目录。Compose 默认使用 `ghcr.io/xiaoxiaohai/pleat-relay:latest`。仓库尚未发布镜像或需要本地编译时，注释 `docker-compose.yml` 中 routed 的 `image:` 行，启用紧接着的 `build: .`。

1. **初始化。** 将域名填入 `PLEAT_PUBLIC_DOMAIN`（仅域名），将公网 IPv4 填入 `PLEAT_PUBLIC_IP`。脚本需要 Docker 权限及设置文件属组 1000 的权限，会生成随机 TURN 密钥，重复执行会沿用已有密钥。

   ```sh
   cp .env.example .env
   vi .env
   sudo ./init.sh
   ```
2. **启动三个服务。** Caddy 自动申请证书，coturn 会等到证书可读后启动。

   ```sh
   docker compose up -d
   docker compose ps
   ```
3. **邀请一台电脑。** 将输出第一行的完整邀请链接私下交给这台电脑的管理员。

   ```sh
   docker compose exec routed routed invite create
   ```

在支持自建服务的 **Mac 或 Windows 主机版** Pleat 中，打开 **设置 → 连接服务 → 自己的服务器**（Windows 可从主机侧栏进入「连接服务」），粘贴完整邀请链接，核对并确认域名。打开「配对手机」，用 iOS、Android 或鸿蒙原生 App 扫描新的二维码。此前已配对的手机也需要重新扫码。每个邀请可注册一台主机，默认 15 分钟有效。可用 `invite create --ttl 30m --label 'Office Mac'` 设置时限和备注。

## 服务器能看到什么

```mermaid
flowchart LR
    P[手机原生 App] <-->|WSS| C[Caddy]
    H[Pleat 电脑主机] <-->|WSS| C
    C <-->|路由和加密信令| R[routed]
    H <-->|直连 WebRTC 加密媒体| P
    H <-->|加密媒体| T[coturn]
    T <-->|加密媒体| P
```

上图为域名模式，Caddy 终止外层 HTTPS/WSS。纯 IP 模式由 routed 直接终止 TLS，主机和手机校验网关指纹。手机在信令隧道内与电脑建立第二层端到端 TLS 连接，并校验配对时取得的主机证书指纹。网关转发内层 TLS 密文。WebRTC 媒体经过 coturn 时仍保持端到端加密。节点可以看到路由标识、IP、连接时间、流量大小及服务控制消息。公网证书私钥无法解开内层会话。

coturn 配置内置 IPv4 与 IPv6 对端地址限制，防范服务器端请求伪造（SSRF），涵盖回环、链路本地、私网或唯一本地地址及组播等范围。中继配置、凭据签发和管理命令的源码均可审计。详见[安全模型与漏洞报告](SECURITY.md)。

| 公网端口 | 用途 |
| --- | --- |
| TCP 80、443 | Caddy 签发证书、HTTPS 与 WSS |
| UDP 和 TCP 3478 | STUN/TURN 监听，客户端普通 TURN 使用 UDP |
| TCP 5349 | TURN over TLS |
| UDP 49152–49400 | 实际分配的双向媒体中继端口 |

网关的 TCP 39876 仅在 Docker 内部网络使用。管理命令通过本机 Unix 套接字执行。

## 从另一个网络验证中继

以下示例使用域名模式；纯 IP 模式的命令见方式一。在服务器上签发一组最长两分钟有效的探测凭据。

```sh
docker compose exec routed routed turn-probe-cred
```

将 `selfcheck.py` 复制到使用另一条互联网接入的电脑，填入刚收到的 `username` 和 `credential`，用 Python 3 执行。探测端会开启独立 UDP 套接字，其公网映射须可达。

```sh
python3 selfcheck.py --domain relay.example.org --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

自动化可通过标准输入传入一行口令，或从环境变量 `PLEAT_TURN_USER`、`PLEAT_TURN_PASS` 读取凭据。

| 层级 | 实际检查 |
| --- | --- |
| 网关 | 公网 DNS、HTTPS 健康接口返回 204、未授权 WebSocket 注册返回 401 |
| 证书 | HTTPS 和 TURN/TLS 的证书链、域名，剩余有效期超过七天 |
| 路由隔离 | 官方更新接口返回 404 |
| 真实中继 | 分别经 UDP 和 TLS 分配公网中继地址，校验受限对端被拒，并与独立 UDP 对端双向收发随机数据 |

通过探测说明该网络可以使用节点。判断某次手机会话是否真正走中继，需要查看那次会话选中的 ICE 路径。

## 撤权、备份与回滚

```sh
docker compose exec routed routed host list
docker compose exec routed routed host list --json
docker compose exec routed routed host revoke ROUTE_ID
```

列表包含路由 ID、备注、状态、最近 IP 和信令字节数。撤权会关闭已打开的信令隧道，阻止该主机重连、获取新 TURN 凭据。已经建立的直连媒体会话、此前签发的 TURN 凭据分别有自己的生命周期。重新授权需要签发新邀请。

* **备份。** 记录 Git 版本和各镜像的摘要，可用 `docker compose images` 查看在用镜像。用 `docker compose stop` 停机，将 `.env`、`secrets/turn_secret`、`pleat_state` 和 `caddy_data` 两个卷安全归档，保留数字属主与权限。默认项目名下的实际卷名为 `pleat_pleat_state` 和 `pleat_caddy_data`。前者保存主机注册和撤权记录，后者保存证书私钥与 ACME 账户。完成后执行 `docker compose start`。
* **恢复。** 在目标机使用备份对应的 Compose 版本和镜像，启动前恢复文件和卷。保留原域名，公网 IP 变动时同步更新域名解析与配置。执行 `sudo ./init.sh`、`docker compose up -d`，检查主机列表并重新运行外网自检。
* **升级与回滚。** 先做备份。生产环境可将各服务镜像固定到版本标签或摘要。切到新版本并更新镜像引用后，执行 `docker compose pull && docker compose up -d`。使用本地源码构建时执行 `docker compose up -d --build`。回滚时还原先前的代码版本和镜像引用。如果状态格式变化，同时恢复对应快照，随后复查主机列表与外网中继。旧快照可能恢复已撤销主机的权限，恢复后应逐项核对。

域名模式备份示例。以节点管理员身份停机后执行以下命令，再将输出目录转存到加密存储。

```sh
umask 077
mkdir -p backups
backup=$(mktemp -d "$PWD/backups/node.XXXXXXXX")
tar -cpf "$backup/config.tar" .env secrets/turn_secret
docker run --rm -v pleat_pleat_state:/state:ro -v pleat_caddy_data:/tls:ro \
  alpine:3.22 tar -C / -cf - state tls > "$backup/volumes.tar"
echo "$backup"
```

在新节点上，将 `backup` 设为已转移的备份目录，切到对应版本的仓库根目录，在初始化前将数据还原到**空卷**。

```sh
umask 077
mkdir -p secrets
tar -xpf "$backup/config.tar"
docker run --rm -i -v pleat_pleat_state:/state -v pleat_caddy_data:/tls \
  alpine:3.22 tar -C / -xpf - < "$backup/volumes.tar"
```

## 常见问题（FAQ）

### 为什么开源中继，而五个原生端保持闭源？

自建节点掌管主机注册、信令路由和 TURN 凭据签发。公开网关源码和中继配置，让运营者可以审计并自行运行这些服务。Mac、Windows 两个主机端和三个手机控制端作为闭源产品单独分发。手机通过配对取得的主机证书指纹核验内层端到端 TLS 连接。网关只转发内层密文，coturn 转发的 WebRTC 媒体也已加密。运营者可以看到连接元数据，但无法从转发流量窥屏、读取键盘输入或剪贴板内容。用户仍需信任两端运行的软件。[安全模型](SECURITY.md)

### 服务器的 80/443 已被 Nginx、Caddy 或 Traefik 占用怎么办？

沿用现有 HTTPS 入口，将 `/r/*` 和 WebSocket 转发给本机回环地址上的网关。示例仅启动 routed 和 coturn，后者可在宿主机证书续期后热重载。[现有反向代理部署样例](examples/external-proxy/)

### 国内轻量云没有 80/443，或尚未备案怎么办？

先确认服务商允许的端口、服务及备案要求。允许使用 8443 等端口时，可用 DNS-01 验证域名并自动续证。指南给出 Cloudflare、阿里云 DNS 配置、完整邀请链接及仍需放通的 TURN 端口。[非 443 端口与 DNS-01 指南](examples/non-443-dns01/)

### 没装 Docker，可以用 systemd 直接运行二进制吗？

从 v0.1.1 起，按服务器架构下载 `routed-linux-amd64.tar.gz`（x86-64）或 `routed-linux-arm64.tar.gz`（AArch64），并下载同一 Release 的 `SHA256SUMS`。在下载目录执行 `sha256sum --ignore-missing -c SHA256SUMS`，确认对应压缩包显示 `OK` 后解压，将 `routed` 安装至 `/usr/local/bin/routed`。[GitHub Releases](https://github.com/xiaoxiaohai/pleat-relay/releases)

示例服务监听回环地址，主机注册数据保存在 `/var/lib/pleat-routed`。在 `/etc/pleat/routed.env` 设置 `PLEAT_PUBLIC_DOMAIN`、`PLEAT_PUBLIC_IP`，将 32 个随机字节编码为 64 位十六进制字符，存入仅 root 可读的 `/etc/pleat/turn_secret`，并给 coturn 配置同一密钥。将服务文件安装到 `/etc/systemd/system/`，执行 `sudo systemctl daemon-reload && sudo systemctl enable --now routed`，再用 `sudo routed invite create` 签发邀请。HTTPS/WSS 反向代理和 coturn 需单独运行。[systemd 服务文件](examples/systemd/routed.service) · [反代与端口配置](examples/external-proxy/)

## 哪些部分开源

本仓库的 Go 网关 `routed`、Compose 部署文件、中继配置与外网自检工具采用 [GNU Affero General Public License v3](LICENSE)。Caddy、coturn 等上游组件保留各自的许可证。Mac 和 Windows 主机、iPhone、Android 和鸿蒙三个原生控制端，以及官方免运维云节点与更新渠道均为闭源，独立发布。接入自建节点需要使用提供「自己的服务器」入口的主机版本。产品与客户端下载见 [pleatdesk.com](https://pleatdesk.com)。

在仓库根目录执行 `go test -race ./...`、`go build ./...` 即可测试和构建网关。参与开发请参阅[贡献指南](CONTRIBUTING.md)。
