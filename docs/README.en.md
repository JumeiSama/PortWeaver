# PortWeaver · Multi-port proxy for macOS and Windows

[Website](https://jumeisama.github.io/PortWeaver/en/) · [简体中文](../README.md) · [Downloads](https://github.com/JumeiSama/PortWeaver/releases) · [Issues](https://github.com/JumeiSama/PortWeaver/issues)

An independently maintained desktop multi-port proxy based on **[MultiPortProxy](https://github.com/shao-ye/MultiPortProxy)**, for **macOS Apple Silicon and Windows**. Pick nodes from different Clash / v2ray subscriptions and run them together on separate local HTTP / SOCKS5 ports. **mihomo and Xray are bundled**; no external client or engine path is needed.

![PortWeaver interface](screenshot-mixed-subscriptions.png)

## Download

| Platform | Package | Requirements |
| --- | --- | --- |
| macOS Apple Silicon | `darwin-arm64.dmg` or ZIP | macOS 13+, M-series chip |
| Windows x64 | `windows-amd64.zip` | Windows 10/11 64-bit |

Download a package from [Releases](https://github.com/JumeiSama/PortWeaver/releases). On Mac, open the DMG and drag the app into Applications. On Windows, extract the ZIP and launch the executable.

The Mac build is ad-hoc signed and has not been notarized by Apple. The first launch may require permission in System Settings → Privacy & Security. Each package includes a SHA-256 checksum file.

## Features

- Import Clash YAML / JSON, v2ray plain / Base64 subscriptions, or individual share links.
- Combine selected nodes from multiple subscriptions, each with a separate port.
- Preserve existing selections and ports on manual refresh; retain the previous nodes if the refresh fails.
- Search, filter, test latency, and switch between light/dark themes and Chinese/English.

## Get started

1. Add a URL in **Subscriptions**.
2. Enable the nodes you want in **Proxy nodes**, including nodes from different subscriptions.
3. Start the service and copy each node's `127.0.0.1:port` into your application's proxy settings.

New subscription nodes start disabled. Apply changes after modifying the selection while the service is running.

Subscriptions import individual nodes, not Clash rules or groups. Provider-only files require the actual subscription URL. Unsupported entries are skipped with a reason. Updates are manual.

## Documentation and license

[Practical guides](https://jumeisama.github.io/PortWeaver/guides/) · [24-second illustrated walkthrough](https://jumeisama.github.io/PortWeaver/en/#screenshot) (Chinese, example data).

[Usage guide](usage.md) · [Build instructions](build.md) · [Verification](verification.md) (Chinese)

Maintained by [JumeiSama](https://github.com/JumeiSama), based on [shao-ye/MultiPortProxy](https://github.com/shao-ye/MultiPortProxy). Licensed under [MIT](../LICENSE), with the original copyright retained. Bundled components have their own licenses; see [third-party notices](../THIRD_PARTY_NOTICES.md).
