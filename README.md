# PortWeaver · 多端口代理

> 由 [JumeiSama](https://github.com/JumeiSama) 维护，基于 [shao-ye/MultiPortProxy](https://github.com/shao-ye/MultiPortProxy)。PortWeaver 使用独立名称、交织线路图标和应用标识，保留上游 MIT 版权声明。源码、问题反馈和发行包以本仓库为准。

<div align="center">

**[English](#english) ｜ [简体中文](#中文)**

[![源码仓库](https://img.shields.io/badge/GitHub-JumeiSama%2FPortWeaver-24292f?style=for-the-badge&logo=github)](https://github.com/JumeiSama/PortWeaver)
[![下载](https://img.shields.io/badge/下载-Releases-5369e8?style=for-the-badge)](https://github.com/JumeiSama/PortWeaver/releases)
[![License](https://img.shields.io/badge/License-MIT-34d399?style=for-the-badge)](LICENSE)

</div>

一个支持 **macOS Apple Silicon 与 Windows** 的桌面工具：把多个代理节点分别映射到本机的不同端口，每个端口同时提供 **socks5 和 http 代理**（mixed 模式），让指纹浏览器（AdsPower 等）的不同环境可以同时使用不同的节点出口。

> **内置 mihomo + Xray 双内核**，首次启动从程序内部校验并释放，无需安装 v2rayN、指定内核路径或联网下载内核。macOS 使用原生 WebKit 窗口和菜单栏，Windows 保留托盘与独立应用窗口。

![应用界面截图](docs/screenshot.png)

---

## 中文

### 背景

v2rayN / Clash 这类客户端通常只暴露一个固定的本地端口，所有流量都走「当前激活」的那一个节点。当你需要让指纹浏览器的多个环境窗口**同时**走不同节点时，单一端口无法满足。

本工具为每个节点单独开一个本地端口，互不干扰：

```
指纹浏览器环境1 ──→ 127.0.0.1:20001 ──┐
指纹浏览器环境2 ──→ 127.0.0.1:20002 ──┤  内核（mihomo/xray）    节点1
指纹浏览器环境3 ──→ 127.0.0.1:20003 ──┼─（程序内置双内核）──→  节点2
指纹浏览器环境4 ──→ 127.0.0.1:20004 ──┘                        节点3...
```

### 特性

- **多端口映射**：每个节点一个本地端口，同时支持 socks5 与 http（mixed）。
- **订阅管理**：添加 Clash YAML、Clash JSON 或 v2ray 明文／Base64 订阅链接，自动解析节点并支持手动更新。
- **跨订阅组合**：按订阅来源与启用状态筛选，单个开关或批量启用不同订阅的节点，共同运行；每个节点独立端口。
- **保留选择**：订阅更新保留现有节点的启用状态与端口；失败保留旧快照，新节点默认未启用。
- **批量导入**：直接粘贴 v2rayN 的节点分享链接，支持多行。
- **协议支持**：VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / VLESS-xhttp。
- **双内核架构**：常规协议走 mihomo；xhttp 传输节点自动改由 xray 内核承载并桥接，对外端口用法完全一致。
- **延迟测试**：一键测试每个端口的实际连通性与延迟。
- **自动恢复**：上次退出时服务在运行的话，下次启动自动恢复。
- **内置内核**：固定版本、SHA-256 校验、缓存损坏自动恢复；不依赖外部客户端。
- **mac arm64**：原生 `.app`、WebKit 窗口、菜单栏入口，支持 Apple Silicon。
- **新版界面**：概览统计、节点搜索与协议筛选、批量操作、明暗主题、中英文、响应式布局。
- **稳定启停**：检查端口占用与桥接冲突，等待内核实际就绪，重启时等待端口释放。

### 平台与内核

| 平台 | 发行文件 | 要求 |
| --- | --- | --- |
| macOS Apple Silicon | `PortWeaver-<版本>-darwin-arm64.dmg`（拖拽安装），另提供 ZIP | macOS 13 或更高版本，M 系列芯片 |
| Windows x64 | `PortWeaver-<版本>-windows-amd64.zip`，内含 `.exe` | Windows 10/11 64 位 |

发行包包含 mihomo **v1.19.34** 和 Xray **v26.11.9**。常规节点由 mihomo 承载，VLESS-xhttp 自动使用 Xray 桥接。首次使用不需要网络下载内核；连接远程节点仍需要正常网络。

macOS 目前生成的是临时签名构建，尚未使用 Apple Developer ID 签名和公证。若系统阻止首次打开，请先核对校验值，再通过「系统设置 → 隐私与安全性」允许打开；不要全局关闭 Gatekeeper。

### 使用步骤

1. 从 [Releases](https://github.com/JumeiSama/PortWeaver/releases) 下载 PortWeaver 安装包，或使用自行构建的 `dist/` 文件。macOS 打开 DMG，将 `PortWeaver.app` 拖到「应用程序」后打开；Windows 解压 ZIP 后双击 `.exe`。
2. 打开**订阅管理**，粘贴 `http://` 或 `https://` 订阅地址，可为每个订阅设置名称。支持 Clash 的 `proxies` YAML／JSON，以及 v2ray 常见的逐行分享链接和整体 Base64 订阅。
3. 点击订阅卡片中的**选择节点**，打开该来源的节点列表。可用每行的**启用**开关，也可勾选多个节点后点击**启用所选**。切换订阅筛选时勾选仍会保留，因此可以一次启用来自多个订阅的节点。旧版和手动导入的节点默认启用，新订阅节点默认未启用。
4. 点击**启动服务**，只为已启用节点补齐独立端口；也可先点击**分配端口**或手动指定。调整启用状态后，运行中的服务点击**立即应用**生效。
5. 需要更新订阅时，点击**更新**或**更新全部**。节点改名或同名同地址节点轮换凭据会保留端口与启用状态；新节点等待选择，已下架节点移除，更新失败保留上次成功结果。也可继续用**导入节点**粘贴分享链接。
6. 在指纹浏览器的代理设置中填写：
   - 代理类型：`socks5` 或 `http` 均可
   - 主机：`127.0.0.1`
   - 端口：节点对应的本地端口（表格中点击代理地址即可复制）

### 订阅格式与范围

- Clash 订阅保存完整节点字段（例如 WebSocket、TLS、Reality、SS 插件选项），按节点抽取，不导入原配置的规则、代理组或监听端口。仅包含 `proxy-providers` 的配置请使用其中实际的订阅地址。
- v2ray 订阅复用分享链接解析，支持 VLESS、VMess、Trojan、Shadowsocks、Hysteria2 与 VLESS XHTTP。Clash YAML 形式的 XHTTP 和依赖 `dialer-proxy` 的链式节点暂不支持；解析时会显示跳过数量与原因。
- 同名节点可来自不同订阅并同时启用，应用会为内核生成互不重复的名称。停用节点保留已分配端口，订阅数据与选择均随本地配置保存。
- 当前提供手动更新；单份订阅最多 8 MB、10000 个节点。订阅地址可能包含访问令牌，存入本机私有配置文件，不经过第三方转换服务。

### 数据保存

- macOS：`~/Library/Application Support/PortWeaver/`，更新或移动 `.app` 不影响配置。
- 首次运行若新版配置不存在，会读取旧本地 `MultiPortProxy` 目录的节点及偏好，另存到新版目录；旧文件保持原样，迁移后请手动启动服务。
- Windows：保存在 `.exe` 所在目录，支持便携使用，请放在可写目录。
- 开发与测试可通过 `MPP_DATA_DIR` 指定独立数据目录；`MPP_NO_UI=1` 可关闭窗口。
- 升级前建议备份 `state.json`。旧版节点与设置可继续读取，旧的手动内核路径不再使用。
- 默认只允许本机代理连接。开启「允许局域网连接」会将代理端口暴露给局域网，代理端口未启用认证。

### 从源码构建

需要 Go 1.27.4、Python 3；原生 macOS 构建还需要 Xcode Command Line Tools。无需 npm 或前端构建步骤。

```bash
git clone https://github.com/JumeiSama/PortWeaver.git
cd PortWeaver
# macOS Apple Silicon：校验官方下载文件、嵌入双内核，并生成 .app、ZIP 和拖拽安装 DMG。
python3 scripts/package.py --target darwin-arm64 --version v1.2.0
# Windows x64：支持在 macOS / Windows / Linux 构建。
python3 scripts/package.py --target windows-amd64 --version v1.2.0
```

只编译当前平台可先运行 `python3 scripts/prepare_cores.py --target darwin-arm64`，再 `go build -o dist/PortWeaver .`。两个目标共用 `cores/` 暂存目录，本地请顺序构建。固定版本与下载校验值位于 `scripts/cores.lock.json`；更新内核时同时更新第三方说明。

```bash
# macOS：包含真实双内核的 HTTP / SOCKS5 转发、重启、退出与端口释放测试。
MPP_INTEGRATION=1 go test -race ./...
go vet ./...
```

GitHub Actions 对 mac arm64 和 Windows x64 运行测试与打包。推送 `v*` 标签会创建包含两个平台归档、SHA-256 文件、许可证和对应源码的 Release；普通提交与 PR 仅上传构建产物。

### 许可证

本项目自身源码保持 [MIT](LICENSE)。发行包同时包含独立进程运行的 mihomo（GPL-3.0）与 Xray-core（MPL-2.0）；保留 `licenses/`、`sources/` 和 [第三方说明](THIRD_PARTY_NOTICES.md) 后再分发。

### 常见问题

- **AdsPower「检查代理」报失败，但浏览器实际能用？**
  若 v2rayN 同时开着系统代理，AdsPower 的代理检查器可能把系统代理叠加进检测链路而误报失败。直接打开浏览器环境访问 `https://ip.sb` 验证真实出口 IP 即可；实际浏览不受影响。

- **xhttp 节点连不上？**
  无需设置内核路径。先查看「运行日志」，检查链接的传输参数、TLS / Reality 配置、远端连通性及本地端口是否占用。xhttp 节点自动交给内置 Xray。

- **杀毒软件拦截 / 无法运行？**
  参见 [下载校验说明](docs/download-safety.md)，先核对归档 SHA-256，再向安全厂商提交误报反馈。

### 💬 交流与反馈

PortWeaver 的问题和建议请提交到 [Issues](https://github.com/JumeiSama/PortWeaver/issues)。原项目社区为 [上游 Telegram 交流群](https://t.me/MultiPortProxy)。

### ❤️ 支持上游作者

以下赞助入口属于原项目作者 shao-ye，不属于 PortWeaver 维护者。

公开 GitHub Sponsors 支持者会自动展示在[项目官网鸣谢墙](https://mpp.shaoyeai.com/#sponsor)。隐私赞助不会公开身份。

国际用户可以通过 GitHub Sponsors 支持项目：

[![GitHub Sponsors](https://img.shields.io/badge/GitHub_Sponsors-%E8%B5%9E%E5%8A%A9%E9%A1%B9%E7%9B%AE-EA4AAA?style=for-the-badge&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/shao-ye)

中国大陆用户可以使用微信或支付宝：

[![请我喝杯咖啡](https://img.shields.io/badge/%E2%98%95_%E8%AF%B7%E6%88%91%E5%96%9D%E6%9D%AF%E5%92%96%E5%95%A1-%E5%BE%AE%E4%BF%A1%20%2F%20%E6%94%AF%E4%BB%98%E5%AE%9D-07C160?style=for-the-badge&logo=wechat&logoColor=white)](https://mpp.shaoyeai.com/#sponsor)

<details>
<summary>📱 点击展开微信赞赏码 / 支付宝收款码</summary>
<br>
<p>
  <img src="docs/donate-wechat.jpg" alt="微信赞赏码" height="260">
  <img src="docs/donate-alipay.png" alt="支付宝收款码" height="260">
</p>
</details>

### 免责声明

本工具仅用于在**本机**对你**自己拥有合法使用权**的代理节点做端口管理与分发，方便多环境调试等技术用途。使用者须遵守所在国家和地区的法律法规，并对自己的使用行为负全部责任。作者不对任何滥用行为承担责任。

---

## English

A desktop tool for macOS Apple Silicon and Windows that maps multiple proxy nodes to **separate local ports**, each exposing both **socks5 and http** (mixed mode). This lets different profiles of an antidetect browser (e.g. AdsPower) use different proxy egress nodes **at the same time** — something a single shared local port cannot do.

### Highlights

- **One local port per node**, each speaking socks5 + http simultaneously.
- **Bulk import** of share links (VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / VLESS-xhttp).
- **Dual-core**: regular protocols run on the `mihomo` core; `xhttp` transport nodes are transparently bridged through the `xray` core.
- **Bundled mihomo + Xray**: verified and extracted locally; no external client, executable path or runtime download is needed.
- **Native macOS `.app`** with WebKit and a menu bar entry; Windows tray support.
- **Redesigned UI** with search, protocol filters, batch actions, light/dark themes, English/Chinese and responsive layouts.
- **Latency tests**, **auto-resume**, conflict checks and reliable core restarts.

### Requirements and use

Download the complete package from [Releases](https://github.com/JumeiSama/PortWeaver/releases) for **macOS 13+ Apple Silicon** (`darwin-arm64`) or **Windows 10/11 x64** (`windows-amd64`). Extract it, launch the app, import share links and start the service. Each node gets a local HTTP/SOCKS5 mixed port. Both cores are included.

The macOS build is ad-hoc signed and has not been notarized with an Apple Developer account. Verify the archive checksum before allowing the first launch in System Settings → Privacy & Security.

Data lives in `~/Library/Application Support/PortWeaver/` on macOS and beside the executable on Windows. `MPP_DATA_DIR` overrides this location. Back up `state.json` before upgrading. LAN access is off by default; enabling it exposes unauthenticated proxy ports to your local network.

### Build and verify

Go 1.27.4 and Python 3 are required. Native macOS builds also need Xcode Command Line Tools. No frontend build step is needed.

```bash
python3 scripts/package.py --target darwin-arm64 --version v1.2.0
python3 scripts/package.py --target windows-amd64 --version v1.2.0
```

Build targets sequentially because they share the `cores/` staging directory. Downloads are pinned and checked in `scripts/cores.lock.json`. GitHub Actions tests and packages both targets; version tags publish a release. On macOS, run `MPP_INTEGRATION=1 go test -race ./...` after preparing the matching cores to test actual HTTP/SOCKS5 forwarding and lifecycle handling.

### Subscriptions

Add a Clash YAML/JSON or v2ray plain/Base64 subscription URL in **Subscriptions**, then choose nodes using the **Enable** switch or bulk **Enable selected** action. Source filters retain bulk selection, so nodes from multiple subscriptions can run together on dedicated ports. New subscription nodes start disabled; existing manual nodes remain enabled. Start or restart the service to apply changes.

Manual updates preserve matching node ports and enabled states, keep the previous snapshot on failure, and remove withdrawn nodes. Only `proxies` are imported from Clash configuration; provider-only files require the actual provider URL. Rules, groups and listener settings are not imported. Clash YAML XHTTP and `dialer-proxy` chains are skipped with diagnostics; VLESS XHTTP share links remain supported. Limits: 8 MB and 10000 nodes per subscription. Subscription URLs are stored locally; no third-party conversion service is used.

### License and bundled components

The application's own source is [MIT](LICENSE). The archive also distributes independent mihomo (GPL-3.0) and Xray-core (MPL-2.0) executables. Keep the bundled `licenses/`, `sources/` and [third-party notices](THIRD_PARTY_NOTICES.md) when redistributing.

### 💬 Community

Report PortWeaver issues and suggestions in [Issues](https://github.com/JumeiSama/PortWeaver/issues). The original project maintains its own [Telegram group](https://t.me/MultiPortProxy).

### ❤️ Support the upstream author

The following donation links belong to the original author, shao-ye, rather than the PortWeaver maintainer.

Public GitHub Sponsors supporters are automatically listed on the [project sponsor wall](https://mpp.shaoyeai.com/#sponsor). Private sponsorships never reveal identity.

International supporters can use GitHub Sponsors:

[![GitHub Sponsors](https://img.shields.io/badge/GitHub_Sponsors-Support_this_project-EA4AAA?style=for-the-badge&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/shao-ye)

Supporters in mainland China can use WeChat or Alipay:

[![Buy me a coffee](https://img.shields.io/badge/%E2%98%95_Buy_me_a_coffee-WeChat%20%2F%20Alipay-07C160?style=for-the-badge&logo=wechat&logoColor=white)](https://mpp.shaoyeai.com/#sponsor)

<details>
<summary>📱 WeChat reward code / Alipay QR code</summary>
<br>
<p>
  <img src="docs/donate-wechat.jpg" alt="WeChat reward code" height="260">
  <img src="docs/donate-alipay.png" alt="Alipay QR code" height="260">
</p>
</details>

### Disclaimer

This tool is intended solely for managing and fan-out of proxy nodes you are **legally entitled to use**, on your **own machine**, for technical purposes such as multi-profile testing. You are responsible for complying with the laws and regulations in your jurisdiction. The author assumes no liability for misuse.
