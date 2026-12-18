<div align="center">

# Pleat Relay

*用手机原生操控电脑上的单个窗口——搭配你自己的 2 分钟零域名开源中继。*

[![AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](https://github.com/xiaoxiaohai/pleat-relay/blob/main/LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/xiaoxiaohai/pleat-relay/ci.yml?branch=main&label=CI)](https://github.com/xiaoxiaohai/pleat-relay/actions/workflows/ci.yml)
[![Latest Release](https://img.shields.io/github/v/release/xiaoxiaohai/pleat-relay?label=release)](https://github.com/xiaoxiaohai/pleat-relay/releases/latest)
[![GHCR Container Image](https://img.shields.io/static/v1?label=GHCR&message=xiaoxiaohai/pleat-relay&color=blue)](https://ghcr.io/xiaoxiaohai/pleat-relay)
[![Website](https://img.shields.io/badge/website-pleatdesk.com-0f766e)](https://pleatdesk.com)

[English](README.md) · **简体中文**

[为什么选 Pleat](#为什么选-pleat) · [获取客户端](#获取-pleat-全端客户端) · [快速部署](#方式一--纯公网-ip-两分钟部署推荐两个容器) · [安全架构](#服务器能看到什么) · [FAQ](#常见问题faq)

<br>

![Pleat — 用手机原生操控 Mac 单个应用窗口](assets/hero.png)

</div>

**Pleat** 让手机在异地原生操控 Mac 或 Windows 电脑上的单个应用窗口。**Pleat Relay** 是官方开源的自托管信令网关与 WebRTC 中继套件。与 RustDesk Server 类似，你可以在自己的 Linux 服务器上运行连接所需的信令与中继基础设施：手机与电脑能打通直连时媒体点对点直传，无法直连时才经过你的 `coturn` 服务器中继。

## 为什么选 Pleat？

* **单窗聚焦，专为手机竖屏打造。** 不再把 4K 整块桌面缩成蚂蚁字反复缩放拖拽。Pleat 原生流式传输你选中的单个应用窗口，让可调整大小的窗口贴合手机竖屏比例，并配备原生触控板手势、电脑快捷键、剪贴板同步、文件传输与语音输入。
* **高帧清晰 + 物理网卡直连优化。** 支持 1K / 2K / 4K 分辨率与 30 / 60 fps 动态画质帧率切换。画面优先通过物理网卡建立 WebRTC P2P 直连，仅在跨网穿透受限时才回落到你自建的 `coturn` 中继。
* **2 分钟纯公网 IP 自建（无需域名、无需 80/443）。** 对标 RustDesk Server 的低门槛：`routed` 自动签发带 IP-SAN 的自签 TLS 证书与固定 `gwpin` 网关指纹；同时完整保留域名 + Caddy 自动证书，以及已有 Nginx / Caddy / Traefik 反向代理模式。
* **手机零手填，按电脑粒度官方与自建共存。** 电脑切换自建服务器后，手机直接扫码即可接入，无需在手机端手敲地址或密钥。一部手机可同时管理官方线路电脑和多台不同自建节点上的电脑。
* **端到端加密 + 可审计安全底座。** 手机在信令隧道内与电脑建立内层端到端 TLS 并核验配对时的主机证书指纹，中继节点仅转发密文、不可窥屏。内置全套 IPv4/IPv6 防 SSRF 规则、一次性 URL Fragment 邀请、毫秒级撤权踢线，以及 `selfcheck.py` 跨网双向真中继自检。

## 获取 Pleat 全端客户端

Pleat Relay 是开源的服务器端中继套件。要连接你的设备，请在电脑上安装 Pleat 主机端，在手机上安装对应的原生控制端：

| 平台 | 角色 | 下载与说明 |
| --- | --- | --- |
| **macOS** | 桌面主机 | [pleatdesk.com](https://pleatdesk.com) · Apple Silicon（macOS 14+），Developer ID 签名并通过 Apple 公证 |
| **Windows** | 桌面主机 | [pleatdesk.com](https://pleatdesk.com) · Windows 10 / 11（x64） |
| **iOS / iPadOS** | 移动控制端 | [App Store](https://apps.apple.com/app/id6839057122) · 原生 iPhone / iPad 应用（iOS / iPadOS 16+） |
| **Android** | 移动控制端 | [pleatdesk.com](https://pleatdesk.com) · 官网下载与发行说明（Android 10+） |
| **HarmonyOS** | 移动控制端 | [pleatdesk.com](https://pleatdesk.com) · 官网下载与发行说明 |

> **开源与闭源边界：** 本仓库的 Go 信令网关（`routed`）、Compose 部署编排、`coturn` 配置模板与外网自检工具均以 [AGPL-3.0](LICENSE) 开源；五个原生客户端及官方免运维云节点为闭源产品，独立发布。完整信任边界请参阅[开源与闭源边界](#开源与闭源边界)与[安全模型](SECURITY.md)。

---

## 部署方式一览

准备一台拥有固定公网 IPv4 的 Linux 服务器，安装 Docker Engine、Compose v2 和 OpenSSL，并在云安全组与主机防火墙放通所选模式对应的端口：

| 模式 | 容器组成 | HTTPS/WSS | TURN 监听 | 媒体中继 | 适用场景 |
| --- | --- | --- | --- | --- | --- |
| **纯公网 IP**（`docker-compose.ip.yml`） | `routed` + `coturn` | TCP 8443（可改） | UDP/TCP 3478 | UDP 49152–49400 | 门槛最低，无需域名，无需 80/443 |
| **域名 + Caddy**（`docker-compose.yml`） | `caddy` + `routed` + `coturn` | TCP 443，另开 TCP 80 签发证书 | UDP/TCP 3478、TCP 5349 | UDP 49152–49400 | 自动签发公信 CA 证书并启用 TURN/TLS（5349） |
| **已有反向代理** | `routed` + `coturn` | 宿主机 Nginx / Caddy / Traefik | UDP/TCP 3478、TCP 5349 | UDP 49152–49400 | 80/443 已被其他网站占用（[配置样例](examples/external-proxy/)） |
| **非 443 + DNS-01** | `caddy` + `routed` + `coturn` | TCP 8443（可改） | UDP/TCP 3478、TCP 5349 | UDP 49152–49400 | 无 80/443 但希望使用域名证书（[配置指南](examples/non-443-dns01/)） |
| **无 Docker（systemd）** | 静态二进制 + 反代 + `coturn` | 宿主机反代 | UDP/TCP 3478、TCP 5349 | UDP 49152–49400 | 直接部署静态可执行文件（[Releases](https://github.com/xiaoxiaohai/pleat-relay/releases)） |

---

## 方式一 · 纯公网 IP 两分钟部署（推荐，两个容器）

克隆[本仓库](https://github.com/xiaoxiaohai/pleat-relay)。在项目目录中，将公网 IPv4 填入 `.env` 的 `PLEAT_PUBLIC_IP`，留空 `PLEAT_PUBLIC_DOMAIN`，必要时通过 `PLEAT_PUBLIC_PORT` 修改默认的 `8443` 端口。Compose 默认拉取 `ghcr.io/xiaoxiaohai/pleat-relay:latest`；如需从当前源码本地编译，注释 `docker-compose.ip.yml` 中 `routed` 的 `image:` 行并启用 `build: .`。

```sh
cp .env.example .env
vi .env
sudo ./init.sh
docker compose -f docker-compose.ip.yml up -d
docker compose -f docker-compose.ip.yml exec routed routed gateway-pin
docker compose -f docker-compose.ip.yml exec routed routed invite create
```

把输出第一行的完整邀请链接私下交给 Mac 或 Windows 主机管理员。在主机端打开 **设置 → 连接服务 → 自己的服务器**（Windows 可从主机侧栏进入「连接服务」），粘贴邀请链接，对照服务端 `gateway-pin` 输出核对前 16 位指纹；确认后打开「配对手机」，用支持网关指纹的原生手机 App 扫描新二维码即可。

### 从另一网络验证纯 IP 节点

在服务器上签发一组两分钟有效的探测凭据：

```sh
docker compose -f docker-compose.ip.yml exec routed routed turn-probe-cred
```

在另一条接入网络的电脑上运行 `selfcheck.py`，填入实际公网 IP、完整的 64 位小写指纹和探测凭据。通过 `--turn-pass-stdin` 在隐藏提示符处粘贴短效口令，或使用 `PLEAT_TURN_USER`、`PLEAT_TURN_PASS` 环境变量传入，避免密钥落入 Shell 历史记录或进程列表：

```sh
python3 selfcheck.py --ip PUBLIC_IP --port 8443 --gw-pin FULL_PIN --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

### 纯 IP 模式运维与备份

运维命令统一使用 `docker compose -f docker-compose.ip.yml`。请备份 `.env`、`secrets/turn_secret` 及整个 `pleat_state` 卷——卷内的 `gateway-tls.crt` 和 `gateway-tls.key` 可在重启和迁移恢复后保持网关指纹不变。如果服务器公网 IP 发生变更，先停机备份，再删除这两个证书文件，更新 `PLEAT_PUBLIC_IP` 后启动，重新签发邀请并让手机重新扫码。

---

## 方式二 · 域名与 Caddy 自动证书（三个容器）

准备公网 IPv4、直接指向该 IP 的域名 A 记录、Docker Engine、Compose v2 和 OpenSSL。在云安全组及主机防火墙放通上表域名模式端口；若使用一对一公网 NAT，须保持内外网中继端口号一致。

克隆[本仓库](https://github.com/xiaoxiaohai/pleat-relay)并进入根目录。默认使用 `ghcr.io/xiaoxiaohai/pleat-relay:latest`；如需本地源码编译，注释 `docker-compose.yml` 中 `routed` 的 `image:` 行并启用紧接着的 `build: .`。

1. **初始化。** 复制 `.env.example` 为 `.env`，将纯域名填入 `PLEAT_PUBLIC_DOMAIN`，公网 IPv4 填入 `PLEAT_PUBLIC_IP`。脚本需要 Docker 权限及设置属组 `1000` 的权限，会生成随机 TURN 密钥并在重复执行时保留已有密钥。

   ```sh
   cp .env.example .env
   vi .env
   sudo ./init.sh
   ```

2. **启动三个服务。** Caddy 自动申请并续期证书，`coturn` 会等到证书可读后启动。

   ```sh
   docker compose up -d
   docker compose ps
   ```

3. **邀请一台电脑。** 将输出第一行的完整邀请链接私下交给该电脑管理员。

   ```sh
   docker compose exec routed routed invite create
   ```

在支持自建服务的 **Mac 或 Windows 主机版** Pleat 中，打开 **设置 → 连接服务 → 自己的服务器**，粘贴完整邀请链接并核对显示的域名。打开「配对手机」，用 iOS、Android 或鸿蒙原生 App 扫描新生成的二维码（此前已配对的手机也需要重新扫码）。每个邀请仅可注册一台主机，默认 15 分钟有效；可通过 `invite create --ttl 30m --label 'Office Mac'` 自定义有效期与备注。

---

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

上图为域名模式，Caddy 终止外层 HTTPS/WSS；纯 IP 模式由 `routed` 直接终止 TLS，主机与手机核验其固定网关指纹。在信令隧道内部，手机会与电脑建立**第二层端到端 TLS 连接**，并校验配对时取得的主机证书指纹。网关只负责原样转发内层 TLS 密文，WebRTC 媒体经由 `coturn` 转发时同样保持端到端加密。节点管理员可以看到路由标识、来源 IP、连接时间、流量大小及服务控制消息，但服务器的 TLS 私钥无法解开内层会话，也无法查看画面、键鼠输入或剪贴板内容。

`coturn` 配置内置完整的 IPv4 与 IPv6 对端地址拦截规则，防范服务器端请求伪造（SSRF），覆盖回环、链路本地、运营商级 NAT、私网/唯一本地地址及组播等网段。中继配置、凭据签发与管理命令源码全部可审计，详见[安全模型与漏洞报告](SECURITY.md)。

| 公网端口（域名模式） | 用途 |
| --- | --- |
| TCP 80、443 | Caddy 签发证书、HTTPS 与 WSS |
| UDP 和 TCP 3478 | STUN/TURN 监听（客户端普通 TURN 使用 UDP） |
| TCP 5349 | TURN over TLS |
| UDP 49152–49400 | 实际分配的双向媒体中继端口 |

网关的 TCP `39876` 仅暴露在 Docker 内部网络，管理命令通过本机受控 Unix 套接字与 `routed` 通信。

---

## 从另一个网络验证中继

以下示例对应域名模式（纯 IP 模式命令见[方式一](#从另一网络验证纯-ip-节点)）。先在服务器上签发一组最长两分钟有效的探测凭据：

```sh
docker compose exec routed routed turn-probe-cred
```

将 `selfcheck.py` 复制到使用另一条互联网接入的电脑（其独立 UDP 套接字需具备可达的公网映射），用 Python 3 执行：

```sh
python3 selfcheck.py --domain relay.example.org --turn-user 'EXP:selfcheck' --turn-pass-stdin
```

用于自动化巡检时，可通过标准输入传入一行口令，或使用环境变量 `PLEAT_TURN_USER`、`PLEAT_TURN_PASS` 传递凭据：

```sh
PLEAT_TURN_USER='EXP:selfcheck' PLEAT_TURN_PASS='...' python3 selfcheck.py --domain relay.example.org
```

| 检查层级 | 实际验证内容 |
| --- | --- |
| **网关** | 公网 DNS、HTTPS 健康接口返回 `204`、未授权 WebSocket 注册返回 `401` |
| **证书** | HTTPS 和 TURN/TLS 的证书链与域名匹配，且剩余有效期超过 7 天 |
| **路由隔离** | 官方更新接口（`/r/update`）返回 `404` |
| **真实中继** | 分别经 UDP 和 TLS 分配公网中继地址，确认受限对端被拒，并与独立 UDP 对端双向收发随机载荷 |

自检通过说明该网络可以正常使用你的节点；若要确认某次手机会话实际走直连还是中继，需查看该会话选中的 ICE 路径。

---

## 撤权、备份与回滚

```sh
docker compose exec routed routed host list
docker compose exec routed routed host list --json
docker compose exec routed routed host revoke ROUTE_ID
```

`host list` 输出各主机的路由 ID、备注、状态、最近 IP 和信令字节数。撤权会立即关闭活跃的信令隧道，并阻止该主机重连或获取新 TURN 凭据；已建立的直连媒体会话与此前签发的 TURN 凭据遵循各自的生命周期。重新授权需签发新邀请。

* **备份。** 记录当前 Git 版本和各容器镜像摘要（`docker compose images`）。执行 `docker compose stop` 停机后，安全归档 `.env`、`secrets/turn_secret` 以及 `pleat_pleat_state`（主机注册与撤权记录）和 `pleat_caddy_data`（证书私钥与 ACME 账户）两个命名卷，保留数字属主与权限，完成后执行 `docker compose start`。
* **恢复。** 在目标机器上使用对应版本的 Compose 与镜像，在初始化前将配置文件和卷数据还原到空卷。保留原域名，公网 IP 变动时同步更新 DNS 与 `PLEAT_PUBLIC_IP`，随后执行 `sudo ./init.sh`、`docker compose up -d`、检查 `host list` 并重新跑一次外网自检。
* **升级与回滚。** 升级前先备份，生产环境建议固定镜像标签或摘要。切换代码版本并更新镜像后执行 `docker compose pull && docker compose up -d`（源码构建用 `docker compose up -d --build`）。回滚时恢复先前代码与镜像引用，如状态格式有变化则一并还原快照，恢复后务必复核 `host list`（旧快照可能恢复已撤销主机的权限）。

域名模式备份示例（以管理员身份停机后执行，请将输出目录转存至加密存储）：

```sh
umask 077
mkdir -p backups
backup=$(mktemp -d "$PWD/backups/node.XXXXXXXX")
tar -cpf "$backup/config.tar" .env secrets/turn_secret
docker run --rm -v pleat_pleat_state:/state:ro -v pleat_caddy_data:/tls:ro \
  alpine:3.22 tar -C / -cf - state tls > "$backup/volumes.tar"
echo "$backup"
```

在新节点上恢复（将 `backup` 指向已转移的备份目录，在匹配版本的仓库根目录中还原到**空卷**，随后再执行 `init.sh`）：

```sh
umask 077
mkdir -p secrets
tar -xpf "$backup/config.tar"
docker run --rm -i -v pleat_pleat_state:/state -v pleat_caddy_data:/tls \
  alpine:3.22 tar -C / -xpf - < "$backup/volumes.tar"
```

---

## 常见问题（FAQ）

### 使用、安全与排查

#### 自建链接发出去安全吗？陌生人打开我的 IP 链接会看到我的电脑或蹭流量吗？

区分两种情况，整体可控且陌生人看不到你的电脑：

* **仅打开服务器地址（或已使用/已过期的链接）很安全。** 接入页本身不含任何私密信息；未登记设备无法获取转发凭证，陌生人既看不到你的电脑，也蹭不到你的服务器流量。
* **未使用且未过期的完整邀请链接请私下发送。** 在有效期内谁先使用就能将一台电脑登记到你的服务器；每条邀请码由 256 位随机数生成、只能绑定一台电脑、用过即失效，默认 15 分钟后自动过期，且管理员随时可单台撤销授权。
* **设备隔离 + 端到端加密。** 不同电脑之间完全隔离、互不可见；画面、键鼠操作和剪贴板均在手机与电脑之间直接加密传输，服务器只转发密文，看不到任何内容。

#### 一台自建服务器能给多台电脑、多个家人或同事共用吗？

可以。同一台自建服务器支持接入多台电脑，也适合家人或小团队共用。管理员只需为每台电脑单独生成一条一次性邀请链接，各自用自己的手机扫码配对即可。不同电脑与用户之间完全隔离、互不可见，也无法互相控制；管理员随时可以按单台电脑撤销授权，不影响其他正在使用的设备。

#### 自建需要什么配置的服务器和带宽？

配置门槛很低，**1 核 1G 内存**的 Linux 服务器就能稳定运行。电脑在线待机时几乎不消耗流量；当手机与电脑能够直接连通时，画面直接互传，也不占用服务器带宽。只有在跨网需要走服务器转发时才消耗服务器出口带宽，每路实时画面大约占用 **2–6 Mbps**（取决于清晰度与画面变化频率）：

* **5 Mbps** 带宽通常可流畅支撑约 **1 路**并发画面；
* **50–100 Mbps** 带宽可稳妥支撑约 **10–20 路**并发画面。

#### 为什么不能只开 80/443，还要开放 3478 和 49152–49400 端口？

「建立连接」和「跨网传画面」走的是不同通道：网页入口端口负责让电脑加入服务器、帮手机和电脑找到彼此；真正跨网传输实时画面与声音时，还需要通过 `3478` 端口建立转发通道，并由 `49152–49400` 端口持续转发音视频数据。如果只开了网页端口，设备能连上服务器，但跨网看画面时会一直黑屏或超时。

请在**云服务器安全组**和**系统防火墙**同时放行以下入站端口：

* **纯 IP 模式：** `TCP 8443`（或自定义端口）、`UDP/TCP 3478`、`UDP 49152–49400`
* **域名模式：** `TCP 80`、`TCP 443`、`UDP/TCP 3478`、`TCP 5349`、`UDP 49152–49400`

#### 纯 IP 模式和域名模式有什么区别？为什么纯 IP 邀请链接比较长？

* **纯 IP 模式：** 无需购买域名，也无需解析或备案，2 分钟即可启停。因为没有公信域名证书，邀请链接中会附带一串防篡改的**安全编号**，供客户端核验服务器身份，所以链接会明显更长；首次在浏览器中打开该链接时，会出现自签证书安全提示，确认继续即可。
* **域名模式：** 绑定自有域名后会自动申请受信任证书，链接里不再需要安全编号，不仅更简短好记，在浏览器中打开也不会弹出证书提醒。

#### 官方服务和自建服务器有什么区别？随时能切回来吗？

* **官方服务：** 开箱即用、免维护，提供多线路自动选线、**云端语音**和自动更新。
* **自建服务器：** 连接与转发流量全部只经过你自己的服务器，路径完全自控，不包含**云端语音**和自动更新（客户端更新仍可随时从官网或应用商店获取）。

电脑端与手机端都支持随时一键切回官方服务，也会自动记住你曾接入过的自建服务器，来回切换非常方便。

#### 电脑切到自建服务器后，手机需要重新扫码吗？

不需要反复扫码。已经配对过的手机会自动发现曾经信任过的自建节点，电脑切过去后直接重连即可。只有在**首次接入一台全新的自建服务器**，或者**该设备的授权被撤销后**，才需要重新扫一次电脑上的二维码。

#### 遇到连不上、画面黑屏或语音/操作没反应怎么快速排查？

优先按以下 3 项最常见原因逐一检查：

1. **检查云服务器防火墙端口：** 确认云安全组与系统防火墙均已放行所需端口，重点核对 **`UDP 3478`** 与 **`UDP 49152–49400`**（漏开 UDP 端口最容易导致连不上或画面一直黑屏）。
2. **检查 Mac 系统设置权限：** 打开「系统设置 → 隐私与安全性」，确认已为 Pleat 开启 **屏幕录制**（未开会导致黑屏）和 **辅助功能**（未开会导致只能看、点不动）。
3. **检查手机端网络与麦克风权限：** 确认手机网络正常、未被代理或防火墙拦截，并在手机系统设置中开启 Pleat 的 **麦克风** 权限；如需语音输入，自建节点不含云端语音，可直接使用手机键盘自带的系统语音输入。

### 进阶部署与开源边界

#### 为什么开源中继，而五个原生端保持闭源？

自建节点掌管主机注册、连接路由和转发凭据签发。开源网关源码与中继配置，让运营者可以完整审计并自行托管这些服务。Mac、Windows 两个主机端和三个手机控制端作为闭源产品独立分发。手机通过配对取得的主机证书指纹核验内层端到端加密连接，服务器仅转发密文，运营者可见连接元数据，但无法窥屏、读取键鼠输入或剪贴板内容。用户仍需信任两端运行的软件。（[安全模型](SECURITY.md)）

#### 服务器的 80/443 已被 Nginx、Caddy 或 Traefik 占用怎么办？

保留现有 HTTPS 入口，将 `/r/*` 和 WebSocket 代理到本机回环地址（`127.0.0.1:39876`）上的网关即可。示例仅启动 `routed` 和 `coturn`，后者可在宿主机证书续期后热重载。（[现有反向代理部署样例](examples/external-proxy/)）

#### 国内轻量云没有 80/443，或尚未备案怎么办？

如果不想配置域名，可直接使用[方式一（纯公网 IP 模式）](#方式一--纯公网-ip-两分钟部署推荐两个容器)。若希望使用域名证书，请先确认服务商允许的端口、服务及备案要求；允许使用 `8443` 等端口时，可用 DNS-01 验证域名并自动续证。指南涵盖 Cloudflare、阿里云 DNS 配置、含端口的完整邀请链接及仍需放通的转发端口。（[非 443 端口与 DNS-01 指南](examples/non-443-dns01/)）

#### 没装 Docker，可以用 systemd 直接运行二进制吗？

从 `v0.1.1` 起，可从 [GitHub Releases](https://github.com/xiaoxiaohai/pleat-relay/releases) 按服务器架构下载 `routed-linux-amd64.tar.gz`（x86-64）或 `routed-linux-arm64.tar.gz`（AArch64）以及同一 Release 的 `SHA256SUMS`。在下载目录执行 `sha256sum --ignore-missing -c SHA256SUMS`，确认显示 `OK` 后解压，将 `routed` 安装至 `/usr/local/bin/routed`。

示例服务监听本机回环地址，主机注册数据保存在 `/var/lib/pleat-routed`。在 `/etc/pleat/routed.env` 设置 `PLEAT_PUBLIC_DOMAIN` 和 `PLEAT_PUBLIC_IP`，将 32 个随机字节编码为 64 位十六进制字符存入仅 root 可读的 `/etc/pleat/turn_secret`，并给 `coturn` 配置同一密钥。将服务文件安装到 `/etc/systemd/system/`，执行 `sudo systemctl daemon-reload && sudo systemctl enable --now routed`，再运行 `sudo routed invite create`。HTTPS/WSS 反向代理与 `coturn` 需单独部署。（[systemd 服务文件](examples/systemd/routed.service) · [反代与端口配置](examples/external-proxy/)）

---

## 开源与闭源边界

本仓库的 Go 信令网关（`routed`）、Compose 部署编排、中继配置与外网自检工具（`selfcheck.py`）采用 [GNU Affero General Public License v3](LICENSE)。Caddy、coturn 等上游组件保留各自许可证。Mac 与 Windows 主机端、iPhone/iPad、Android 和鸿蒙三个原生控制端，以及官方免运维云节点与更新渠道均为闭源，独立发布。接入自建节点需要使用提供「连接服务 → 自己的服务器」入口的桌面主机版本。产品介绍与客户端下载见 [pleatdesk.com](https://pleatdesk.com)。

在仓库根目录执行 `go test -race ./...` 和 `go build ./...` 即可本地测试并构建网关。欢迎提交 PR 与反馈，请参阅[贡献指南](CONTRIBUTING.md)。
