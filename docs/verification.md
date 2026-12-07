# 验证与发行

## 本地自动化检查

准备匹配平台的内核后执行：

```bash
python3 scripts/prepare_cores.py --target darwin-arm64
MPP_INTEGRATION=1 go test -race -v ./...
go vet ./...
python3 -m py_compile scripts/prepare_cores.py scripts/package.py
node --check web/app.js
```

测试使用临时数据目录与本机上游服务，无需真实节点密码，不会覆盖个人节点。

`core_test.go` 覆盖：

- 重复代理名称不会死循环。
- 外部端口重复、桥接端口冲突、端口越界与自动分配空间不足。
- 配置保存与加载、内置内核提取、缓存损坏后的完整性恢复。
- 本地管理接口的 Host、Origin 和修改请求方法检查。
- 真正启动内置 mihomo 与 Xray，分别通过两个本地端口执行 HTTP / SOCKS5 转发。
- 正常重启、内核意外退出后的重启、停止后的端口释放，以及占用端口导致启动失败。

启动检查还会通过独立的回环 DIRECT 入口实际请求本机测试服务器，确认转发引擎完成初始化后才报告就绪；不会访问远程测试站点或占用用户节点流量。

集成测试中的 Xray 使用本地直连出站验证桥接链路，mihomo 使用本地 HTTP 上游。它不代表所有协议参数、真实远程服务器或所有 macOS / Windows 版本都已经完成兼容性测试。

`subscriptions_test.go` 覆盖：

- Clash YAML／JSON、独立节点列表、明文分享链接、标准及 URL-safe Base64、换行 Base64、BOM 与注释。
- 无效协议、重复节点、缺失参数、空订阅、多文档 YAML 和仅含 provider 的配置诊断。
- 两个订阅中选择同名节点，共同生成配置；只为已启用节点分配端口。
- 更新、改名和同名同地址节点轮换凭据时保持身份、端口与启用状态；新增候选不触发重启提示。
- 状态保存与加载、下载失败保留旧节点、删除订阅相互隔离、保存失败回滚。
- 下载大小、重定向次数、请求取消和错误信息不回显订阅访问令牌。
- 启动内置 mihomo，从两个订阅各选一个节点，经各自端口执行 HTTP／SOCKS5 请求，并对两个独立上游计数，确认各节点使用对应出口。

## 界面检查

本地使用隔离数据目录运行程序，浏览器自动化覆盖空状态、四种示例节点导入、双内核启停、搜索和协议筛选、轮询期间勾选与输入焦点保持、设置修改提醒、日志暂停、中英文、明暗主题、批量删除与偏好页。检查桌面和窄窗口布局，截图中的域名为 `example.com` 示例地址。

订阅界面另验证 Clash 与 Base64 链接导入、切换订阅后保留勾选、跨来源批量启用、仅启动已启用节点、更新保留端口、失败提示与旧快照保留、重新应用选择、删除隔离，以及 390 像素窄窗口无页面横向溢出。界面示例使用本机临时订阅与测试节点，不代表远程服务器连通性。

![订阅管理](screenshot-subscriptions.png)

![跨订阅选用节点](screenshot-mixed-subscriptions.png)

## 发行验证

使用 `scripts/package.py` 构建完整 ZIP 和 macOS DMG；不要只运行裸 `go build` 后发布缺少内核的程序。脚本校验固定下载摘要、嵌入双内核，附上许可证、对应源码与 SHA-256 文件。版本标签触发 GitHub Actions 的双平台测试与发行。

macOS 构建要求 macOS 主机及 Xcode Command Line Tools，使用临时签名。正式面向公众发行时可在现有打包流程后接入 Developer ID 签名和 Apple 公证。Windows 可在其他平台交叉编译，本地交叉编译成功不等于 Windows 实机测试通过；工作流会在 Windows runner 上运行真实内核测试。

## 更名与配置迁移

PortWeaver 使用独立应用标识 `com.portweaver.desktop`、进程名、图标、菜单栏模板和 macOS 数据目录。`TestRebrandedStateMigration` 用临时文件验证节点及偏好保留、旧文件不变、新配置优先和损坏配置不被静默覆盖；首次迁移不会自动启动代理。
