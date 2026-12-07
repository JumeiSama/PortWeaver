# 从源码构建

[返回项目首页](../README.md)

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

更多测试范围见 [验证与发行](verification.md)。
