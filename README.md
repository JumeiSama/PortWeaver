# PortWeaver · 多端口代理

基于 **[MultiPortProxy](https://github.com/shao-ye/MultiPortProxy)** 独立维护的多端口代理（multi-port proxy）桌面工具，支持 **macOS Apple Silicon 与 Windows**。导入 Clash / v2ray 订阅，跨订阅选择节点并分别提供 HTTP / SOCKS5 端口；内置 **mihomo + Xray**，无需指定内核。

**[项目主页](https://jumeisama.github.io/PortWeaver/) · [下载安装包](https://github.com/JumeiSama/PortWeaver/releases) · [使用指南](docs/usage.md) · [问题反馈](https://github.com/JumeiSama/PortWeaver/issues) · [English](docs/README.en.md)**

![PortWeaver 界面](docs/screenshot-mixed-subscriptions.png)

## 下载

| 平台 | 文件 | 系统要求 |
| --- | --- | --- |
| macOS Apple Silicon | `darwin-arm64.dmg`，另提供 ZIP | macOS 13+，M 系列芯片 |
| Windows x64 | `windows-amd64.zip` | Windows 10/11 64 位 |

前往 [Releases](https://github.com/JumeiSama/PortWeaver/releases) 下载对应文件。Mac 打开 DMG 后拖入「应用程序」；Windows 解压后运行。

Mac 版本尚未经过 Apple 公证，首次打开可能需要在「系统设置 → 隐私与安全性」允许运行。校验方法见 [下载说明](docs/download-safety.md)。

## 主要功能

- **导入订阅**：支持 Clash YAML / JSON、v2ray 明文 / Base64，也可粘贴节点分享链接。
- **跨订阅组合**：从多个订阅选择节点，批量启用，每个节点使用独立端口。
- **保留选择**：手动更新订阅时保留已有节点的端口与启用状态，失败时保留原有节点。
- **日常管理**：节点搜索、筛选、延迟测试、明暗主题和中英文界面。

## 快速开始

1. 在「订阅管理」添加订阅链接。
2. 在「节点列表」启用需要的节点，可以混合多个订阅。
3. 点击「启动服务」，复制节点对应的 `127.0.0.1:端口`，填入浏览器或其他应用的代理设置。

新订阅节点默认未启用；服务运行期间修改选择后，点击「立即应用」。

## 更多说明

- 场景教程：[Mac 多端口代理](https://jumeisama.github.io/PortWeaver/guides/macos-multi-port-proxy/) · [Clash / v2ray 多节点同时使用](https://jumeisama.github.io/PortWeaver/guides/clash-multiple-nodes/) · [MultiPortProxy 迁移](https://jumeisama.github.io/PortWeaver/guides/multiportproxy/)。
- [24 秒操作示意](https://jumeisama.github.io/PortWeaver/#screenshot)（示例数据）。
- [使用指南](docs/usage.md)：订阅格式、数据保存与常见问题。
- [从源码构建](docs/build.md) · [验证与发行](docs/verification.md)。

## 来源与许可

由 [JumeiSama](https://github.com/JumeiSama) 维护，基于 [shao-ye/MultiPortProxy](https://github.com/shao-ye/MultiPortProxy)。项目采用 [MIT 许可](LICENSE)，保留原作者版权声明；内置组件见 [第三方说明](THIRD_PARTY_NOTICES.md)。
