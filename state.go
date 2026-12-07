package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Node 表示一个代理节点：保存原始分享链接、解析后的 mihomo 代理配置、以及分配的本地端口
type Node struct {
	ID             string         `json:"id"`                       // 节点唯一标识（导入时生成）
	Name           string         `json:"name"`                     // 节点显示名称（来自分享链接的备注）
	Link           string         `json:"link"`                     // 原始分享链接（vless:// 等）；Clash 节点改用 Config 保存
	Port           int            `json:"port"`                     // 分配的本地监听端口，0 表示未分配
	Protocol       string         `json:"protocol"`                 // 协议类型：vless/vmess/trojan/ss/hysteria2/vless-xhttp
	SubscriptionID string         `json:"subscriptionId,omitempty"` // 空值表示手动导入；订阅之间不相互去重。
	Disabled       bool           `json:"disabled"`                 // 用反向字段兼容旧配置：未保存此字段的旧节点仍默认启用。
	Config         map[string]any `json:"-"`                        // Clash 原生配置原样保存，避免转成分享链接时丢失传输及 TLS 参数。

	// 以下字段运行时计算，不持久化
	Server   string         `json:"server"`   // 远程服务器地址（用于界面展示）
	Remote   int            `json:"remote"`   // 远程端口（用于界面展示）
	ParseErr string         `json:"parseErr"` // 链接解析失败时的错误信息
	Core     string         `json:"core"`     // 承载内核："mihomo"（默认）或 "xray"（xhttp 节点）
	Proxy    map[string]any `json:"-"`        // 解析后的 mihomo proxy 配置（xray 节点为桥接用的 socks5 配置）
	Xray     map[string]any `json:"-"`        // xray 节点的 outbound 配置（仅 Core=="xray" 时有值）
	DelayMs  int            `json:"delayMs"`  // 最近一次测试延迟（毫秒），0=未测，-1=失败
}

// Settings 保存应用级配置
type Settings struct {
	CorePath string `json:"corePath,omitempty"` // 仅兼容旧配置；运行始终使用内置 mihomo。
	XrayPath string `json:"xrayPath,omitempty"` // 仅兼容旧配置；运行始终使用内置 Xray。
	AllowLan bool   `json:"allowLan"`           // 是否允许局域网连接（监听 0.0.0.0）
	BasePort int    `json:"basePort"`           // 自动分配端口的起始值
}

// AppState 是应用的全局状态，所有读写都需要持有锁
type AppState struct {
	mu             sync.Mutex
	subscriptionMu sync.Mutex      // 串行订阅更新／删除，下载时不阻塞其他状态操作。
	Settings       Settings        `json:"settings"`
	Nodes          []*Node         `json:"nodes"`
	Subscriptions  []*Subscription `json:"subscriptions"`
	AutoStart      bool            `json:"autoStart"` // 上次退出时服务是否在运行，应用启动时据此自动恢复服务
	// CloseAction 决定点击界面窗口关闭按钮(X)时的行为：
	// "ask"=每次询问（默认）, "exit"=直接完全退出, "tray"=最小化到托盘。空串按 "ask" 处理。
	CloseAction string `json:"closeAction"`
	// Language 决定托盘菜单、原生弹窗和网页界面的显示语言："zh-CN" 或 "en"。空串按 "zh-CN" 处理。
	Language string `json:"language"`
	// BrowserChoice 决定托盘打开界面时使用的浏览器："auto"=独立应用窗口（默认），"system"=系统默认浏览器独立窗口，或检测到的浏览器 ID。
	BrowserChoice string `json:"browserChoice"`
	file          string // 持久化文件路径
}

// persistedState 是写入磁盘的精简结构（节点只保留必要字段）
type persistedState struct {
	Settings      Settings        `json:"settings"`
	AutoStart     bool            `json:"autoStart"`
	CloseAction   string          `json:"closeAction"`
	Language      string          `json:"language"`
	BrowserChoice string          `json:"browserChoice"`
	Subscriptions []*Subscription `json:"subscriptions,omitempty"`
	Nodes         []persistedNode `json:"nodes"`
}

type persistedNode struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Link           string         `json:"link,omitempty"`
	Port           int            `json:"port"`
	SubscriptionID string         `json:"subscriptionId,omitempty"`
	Disabled       bool           `json:"disabled,omitempty"`
	Config         map[string]any `json:"config,omitempty"`
}

// GetCloseAction 返回关闭按钮行为；未设置时默认 "ask"（每次询问）
func (st *AppState) GetCloseAction() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.CloseAction == "" {
		return "ask"
	}
	return st.CloseAction
}

// SetCloseAction 设置关闭按钮行为并立即持久化
func (st *AppState) SetCloseAction(action string) {
	st.mu.Lock()
	st.CloseAction = action
	_ = st.saveLocked()
	st.mu.Unlock()
}

// SetAutoStart 设置"下次启动自动恢复服务"标记并立即持久化
func (st *AppState) SetAutoStart(on bool) {
	st.mu.Lock()
	st.AutoStart = on
	_ = st.saveLocked()
	st.mu.Unlock()
}

func normalizeLanguage(language string) string {
	if language == "en" {
		return "en"
	}
	return "zh-CN"
}

// GetLanguage 返回当前界面语言；未设置时默认简体中文。
func (st *AppState) GetLanguage() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return normalizeLanguage(st.Language)
}

// SetLanguage 设置界面语言并立即持久化。
func (st *AppState) SetLanguage(language string) {
	st.mu.Lock()
	st.Language = normalizeLanguage(language)
	_ = st.saveLocked()
	st.mu.Unlock()
}

// GetBrowserChoice 返回当前界面加载浏览器；未设置时默认使用独立应用窗口。
func (st *AppState) GetBrowserChoice() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return normalizeBrowserChoice(st.BrowserChoice)
}

// SetBrowserChoice 设置界面加载浏览器并立即持久化。
func (st *AppState) SetBrowserChoice(choice string) {
	st.mu.Lock()
	st.BrowserChoice = normalizeBrowserChoice(choice)
	_ = st.saveLocked()
	st.mu.Unlock()
}

// exeDir 返回当前可执行文件所在目录；获取失败时退回工作目录
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		wd, _ := os.Getwd()
		return wd
	}
	return filepath.Dir(exe)
}

// LoadState 从磁盘加载状态文件；文件不存在时返回带默认值的新状态
func LoadState() *AppState {
	legacyFile := ""
	if runtime.GOOS == "darwin" && os.Getenv("MPP_DATA_DIR") == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			legacyFile = filepath.Join(dir, "MultiPortProxy", "state.json")
		}
	}
	return loadStateAt(filepath.Join(appDataDir(), "state.json"), legacyFile)
}

// 把文件路径作为参数传入，使迁移可以用临时文件验证，不接触用户真实配置。
func loadStateAt(file, legacyFile string) *AppState {
	st := &AppState{
		Settings: Settings{
			CorePath: "",
			XrayPath: "",
			AllowLan: false,
			BasePort: 20001,
		},
		file: file,
	}
	data, err := os.ReadFile(st.file)
	legacy := false
	// 更名后使用独立目录与单实例锁，避免误激活上游应用。
	// 仅当新版配置不存在时读取旧版数据；不修改旧文件，也不在自定义测试目录迁移。
	if os.IsNotExist(err) && legacyFile != "" {
		data, err = os.ReadFile(legacyFile)
		legacy = err == nil
	}
	if err != nil {
		return st
	}
	var ps persistedState
	if err := json.Unmarshal(data, &ps); err != nil {
		return st
	}
	if ps.Settings.BasePort > 0 {
		st.Settings = ps.Settings
	}
	st.AutoStart = ps.AutoStart
	st.CloseAction = ps.CloseAction
	st.Language = normalizeLanguage(ps.Language)
	st.BrowserChoice = normalizeBrowserChoice(ps.BrowserChoice)
	st.Subscriptions = ps.Subscriptions
	// 旧版手工路径保留在文件中以兼容迁移；启动始终使用随应用分发的内核。
	for _, n := range ps.Nodes {
		node := &Node{ID: n.ID, Name: n.Name, Link: n.Link, Port: n.Port,
			SubscriptionID: n.SubscriptionID, Disabled: n.Disabled, Config: n.Config}
		// 重新解析分享链接，恢复协议信息和 mihomo 配置
		if err := node.reparse(); err != nil {
			node.ParseErr = err.Error()
		}
		st.Nodes = append(st.Nodes, node)
	}
	if legacy {
		// 原版可能仍占用相同代理端口；迁移节点后由用户手动启动，避免首次运行争用端口。
		st.AutoStart = false
		if err := st.Save(); err != nil {
			fmt.Fprintln(os.Stderr, "PortWeaver 配置迁移保存失败:", err)
		}
	}
	return st
}

// Save 在内部加锁后持久化；已经持有 mu 的调用方应使用 saveLocked，避免重复加锁。
func (st *AppState) Save() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.saveLocked()
}

// saveLocked 在已持有锁的情况下执行实际的保存操作
func (st *AppState) saveLocked() error {
	var ps persistedState
	ps.Settings = st.Settings
	ps.AutoStart = st.AutoStart
	ps.CloseAction = st.CloseAction
	ps.Language = normalizeLanguage(st.Language)
	ps.BrowserChoice = normalizeBrowserChoice(st.BrowserChoice)
	ps.Subscriptions = st.Subscriptions
	for _, n := range st.Nodes {
		ps.Nodes = append(ps.Nodes, persistedNode{ID: n.ID, Name: n.Name, Link: n.Link, Port: n.Port,
			SubscriptionID: n.SubscriptionID, Disabled: n.Disabled, Config: n.Config})
	}
	data, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	return writePrivateFile(st.file, data)
}

// reparse 根据原始分享链接重新解析节点，刷新协议、服务器和 mihomo 配置字段
func (n *Node) reparse() error {
	var parsed *Node
	var err error
	if n.Config != nil {
		parsed, err = nodeFromClash(n.Config)
	} else {
		parsed, err = ParseLink(n.Link)
	}
	if err != nil {
		return err
	}
	n.Protocol = parsed.Protocol
	n.Server = parsed.Server
	n.Remote = parsed.Remote
	n.Proxy = parsed.Proxy
	n.Xray = parsed.Xray
	n.Core = parsed.Core
	if n.Name == "" {
		n.Name = parsed.Name
	}
	return nil
}

// AutoAssignPorts 同时预留外部端口与 Xray 桥接端口；先计算完整方案，
// 空间不足时不留下半分配状态，避免自动分配出的配置反而无法启动。
func (st *AppState) AutoAssignPorts() (int, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	used := map[int]bool{}
	for _, n := range st.Nodes {
		if n.Port > 0 {
			used[n.Port] = true
			if n.Core == "xray" {
				used[internalPort(n.Port)] = true
			}
		}
	}
	pending := map[*Node]int{}
	for _, n := range st.Nodes {
		if !n.Disabled && n.Port == 0 && n.ParseErr == "" {
			p := st.Settings.BasePort
			if p < 1 {
				return 0, fmt.Errorf("起始端口必须在 1-55535 之间")
			}
			for p <= 55535 && (used[p] || (n.Core == "xray" && used[internalPort(p)])) {
				p++
			}
			if p > 55535 {
				return 0, fmt.Errorf("可用端口不足，请降低起始端口或减少节点")
			}
			pending[n] = p
			used[p] = true
			if n.Core == "xray" {
				used[internalPort(p)] = true
			}
		}
	}
	for node, port := range pending {
		node.Port = port
	}
	if len(pending) > 0 {
		if err := st.saveLocked(); err != nil {
			for node := range pending {
				node.Port = 0
			}
			return 0, err
		}
	}
	return len(pending), nil
}

// validatePorts 检查所有节点端口是否合法且互不冲突，返回首个错误。
// xray 节点会额外占用"对外端口+10000"作为内部桥接端口，也一并检查冲突。
func (st *AppState) validatePorts() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	seen := map[int]string{}
	for _, n := range st.Nodes {
		if n.Disabled || n.ParseErr != "" {
			continue
		}
		if n.Port <= 0 || n.Port > 55535 {
			return fmt.Errorf("节点「%s」未分配有效端口（须在 1-55535 之间）", n.Name)
		}
		if other, ok := seen[n.Port]; ok {
			return fmt.Errorf("端口 %d 被「%s」和「%s」重复使用", n.Port, other, n.Name)
		}
		seen[n.Port] = n.Name
	}
	// 检查 xray 节点的内部桥接端口是否与其它对外端口冲突
	for _, n := range st.Nodes {
		if n.Disabled || n.ParseErr != "" || n.Core != "xray" {
			continue
		}
		ip := internalPort(n.Port)
		if other, ok := seen[ip]; ok {
			return fmt.Errorf("节点「%s」的内部桥接端口 %d 与「%s」的端口冲突，请调整端口", n.Name, ip, other)
		}
	}
	return nil
}
