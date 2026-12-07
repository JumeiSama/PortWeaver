package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"
)

const maxSubscriptionBytes = 8 << 20
const maxSubscriptionNodes = 10000

// Subscription 只保存一次成功导入的快照。刷新错误单独显示，绝不以空结果覆盖旧节点。
// URL 可能包含访问令牌，因此只写入应用的私有配置文件，错误信息不回显 URL 或响应正文。
type Subscription struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	URL       string   `json:"url"`
	Format    string   `json:"format"`
	UpdatedAt string   `json:"updatedAt"`
	LastError string   `json:"lastError,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	Skipped   int      `json:"skipped"`
}

type subscriptionContent struct {
	Nodes    []*Node
	Format   string
	Warnings []string
	Skipped  int
}

func (c *subscriptionContent) skip(message string) {
	c.Skipped++
	// 节点很多时限制诊断条数；仍返回完整跳过数量，避免界面被数千条错误撑满。
	if len(c.Warnings) < 20 {
		c.Warnings = append(c.Warnings, message)
	}
}

func subscriptionURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, fmt.Errorf("请输入有效的 HTTP 或 HTTPS 订阅链接（不支持链接内的用户名密码）")
	}
	u.Fragment = ""
	return u, nil
}

// 每次拉取使用独立传输器和总超时，连接被取消时及时释放。这里不使用正在运行的
// 节点做代理，避免刷新订阅依赖旧节点；不会执行订阅内的规则、脚本或二次拉取 provider。
func fetchSubscription(ctx context.Context, address string) (*subscriptionContent, error) {
	u, err := subscriptionURL(address)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{ResponseHeaderTimeout: 15 * time.Second, TLSHandshakeTimeout: 10 * time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 25 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("重定向过多")
			}
			if _, err := subscriptionURL(req.URL.String()); err != nil {
				return err
			}
			if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return fmt.Errorf("不允许从 HTTPS 降级")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("无法创建订阅请求")
	}
	// 部分服务根据客户端类型返回格式；使用 mihomo 标识优先获取无损的 Clash 节点配置。
	req.Header.Set("User-Agent", "PortWeaver/1.2 (mihomo)")
	req.Header.Set("Accept", "application/yaml, text/yaml, text/plain, application/json, */*")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("订阅下载失败，请检查网络、证书和链接是否有效")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("订阅服务返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionBytes+1))
	if err != nil {
		return nil, fmt.Errorf("订阅内容读取失败，请稍后重试")
	}
	if len(data) > maxSubscriptionBytes {
		return nil, fmt.Errorf("订阅超过 8 MB，请缩小订阅范围")
	}
	return parseSubscription(data)
}

// 只识别行首的 URI scheme，JSON/YAML 配置中出现的 https:// 不属于分享链接列表。
func isShareURI(line string) bool {
	i := strings.Index(line, "://")
	if i < 1 || i > 32 {
		return false
	}
	for j, r := range line[:i] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || j > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.')) {
			return false
		}
	}
	return true
}

// parseSubscription 自动识别 YAML、JSON（YAML 的子集）、URI 列表和整体 Base64。
// 标准 Clash 只抽取 proxies，不导入全局规则、监听端口或代理组，确保每个本地端口固定到所选节点。
func parseSubscription(data []byte) (*subscriptionContent, error) {
	if len(data) > maxSubscriptionBytes {
		return nil, fmt.Errorf("订阅超过 8 MB")
	}
	body := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if body == "" {
		return nil, fmt.Errorf("订阅内容为空")
	}
	content := &subscriptionContent{Format: "URI"}
	if !strings.Contains(body, "://") {
		compact := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, body)
		if decoded, err := b64Decode(compact); err == nil && strings.Contains(string(decoded), "://") {
			body = strings.TrimSpace(strings.TrimPrefix(string(decoded), "\ufeff"))
			content.Format = "Base64"
		}
	}
	seen := map[string]bool{}
	add := func(node *Node) {
		key := nodeFingerprint(node)
		if seen[key] {
			content.skip("重复节点已跳过")
			return
		}
		seen[key] = true
		node.Disabled = true // 订阅先进入候选列表，由用户从多个来源中自由组合。
		content.Nodes = append(content.Nodes, node)
	}
	// 只在每行第一个有效内容确实是 URI 时按链接列表读取，避免把 YAML 内的 URL 当作分享链接。
	first := ""
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			first = line
			break
		}
	}
	if isShareURI(first) {
		lines := strings.Split(body, "\n")
		if len(lines) > maxSubscriptionNodes*2 {
			return nil, fmt.Errorf("订阅行数过多")
		}
		for i, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			node, err := ParseLink(line)
			if err != nil {
				content.skip(fmt.Sprintf("第 %d 行不是受支持的有效分享链接", i+1))
				continue
			}
			if node.Remote < 1 || node.Remote > 65535 {
				content.skip(fmt.Sprintf("第 %d 行的远程端口无效", i+1))
				continue
			}
			add(node)
		}
	} else {
		content.Format = "Clash"
		var document yaml.Node
		decoder := yaml.NewDecoder(strings.NewReader(body))
		if err := decoder.Decode(&document); err != nil {
			return nil, fmt.Errorf("无法解析订阅：需要 Clash YAML 或 v2ray 的明文／Base64 分享链接列表")
		}
		var extra yaml.Node
		if err := decoder.Decode(&extra); err != io.EOF {
			return nil, fmt.Errorf("订阅应只包含一份 YAML 文档")
		}
		if len(document.Content) != 1 {
			return nil, fmt.Errorf("订阅中没有节点")
		}
		root := document.Content[0]
		var proxies []*yaml.Node
		if root.Kind == yaml.SequenceNode {
			proxies = root.Content
		} else if root.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(root.Content); i += 2 {
				if root.Content[i].Value == "proxies" {
					if root.Content[i+1].Kind != yaml.SequenceNode {
						return nil, fmt.Errorf("Clash 的 proxies 字段应为节点列表")
					}
					proxies = root.Content[i+1].Content
					break
				}
			}
		}
		if len(proxies) == 0 {
			return nil, fmt.Errorf("未找到 proxies 节点列表；仅含 proxy-providers 的配置请使用其实际订阅地址")
		}
		if len(proxies) > maxSubscriptionNodes {
			return nil, fmt.Errorf("单个订阅最多支持 10000 个节点")
		}
		for i, raw := range proxies {
			var config map[string]any
			if err := raw.Decode(&config); err != nil {
				content.skip(fmt.Sprintf("第 %d 个 Clash 节点格式错误", i+1))
				continue
			}
			node, err := nodeFromClash(config)
			if err != nil {
				content.skip(fmt.Sprintf("第 %d 个 Clash 节点：%s", i+1, err))
				continue
			}
			add(node)
		}
	}
	if len(content.Nodes) == 0 {
		return nil, fmt.Errorf("未解析到可用节点，请检查订阅格式、协议或订阅是否已过期")
	}
	if len(content.Nodes) > maxSubscriptionNodes {
		return nil, fmt.Errorf("单个订阅最多支持 10000 个节点")
	}
	return content, nil
}

// 使用 JSON 复制与规范化 map，确保 YAML 的嵌套配置能够持久化，并且刷新不会修改旧节点。
func nodeFromClash(config map[string]any) (*Node, error) {
	raw, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("包含无法保存的 YAML 字段")
	}
	var p map[string]any
	if err = json.Unmarshal(raw, &p); err != nil || p == nil {
		return nil, fmt.Errorf("节点不是有效对象")
	}
	stringField := func(key string) string { s, _ := p[key].(string); return strings.TrimSpace(s) }
	protocol, server := strings.ToLower(stringField("type")), stringField("server")
	// 白名单对应内置 mihomo 的单节点协议；代理组、DIRECT 和 REJECT 不应被当作可连接节点。
	switch protocol {
	case "ss", "ssr", "vmess", "vless", "trojan", "hysteria", "hysteria2", "tuic", "socks5", "http", "snell", "mieru", "anytls":
	default:
		return nil, fmt.Errorf("不支持的节点类型")
	}
	port, err := strconv.Atoi(fmt.Sprint(p["port"]))
	if err != nil || port < 1 || port > 65535 || server == "" {
		return nil, fmt.Errorf("缺少有效的服务器或端口")
	}
	if stringField("dialer-proxy") != "" {
		return nil, fmt.Errorf("依赖 dialer-proxy 的链式节点暂不支持单独导入")
	}
	if network := stringField("network"); network == "xhttp" || network == "splithttp" {
		return nil, fmt.Errorf("Clash XHTTP 配置暂不支持，请使用 VLESS XHTTP 分享链接订阅")
	}
	if (protocol == "vless" || protocol == "vmess" || protocol == "tuic") && stringField("uuid") == "" {
		return nil, fmt.Errorf("缺少 UUID")
	}
	if (protocol == "ss" || protocol == "ssr") && stringField("cipher") == "" {
		return nil, fmt.Errorf("缺少加密方式")
	}
	if (protocol == "ss" || protocol == "ssr" || protocol == "trojan" || protocol == "anytls" || protocol == "tuic" || protocol == "snell") && stringField("password") == "" {
		return nil, fmt.Errorf("缺少密码")
	}
	name := stringField("name")
	if name == "" {
		name = fmt.Sprintf("%s-%s:%d", protocol, server, port)
	}
	p["name"], p["type"], p["server"], p["port"] = name, protocol, server, port
	return &Node{ID: newID(), Name: name, Protocol: protocol, Server: server, Remote: port, Proxy: p, Config: p}, nil
}

// 身份优先由完整连接配置决定（不含备注）；同一订阅改名不会重置 ID、端口和启用状态。
func nodeFingerprint(n *Node) string {
	config := map[string]any{}
	source := n.Proxy
	if n.Core == "xray" {
		source = n.Xray
	}
	for k, v := range source {
		if k != "name" {
			config[k] = v
		}
	}
	raw, _ := json.Marshal([]any{n.Core, config})
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func nodeLocation(n *Node) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%d", n.Name, n.Protocol, n.Server, n.Remote)
}

// updateSubscription 串行化订阅网络操作，网络等待期间释放状态锁，界面、端口编辑和启停仍可工作。
// 提交时与最新状态合并，用户在下载期间改变的端口或启用开关不会被旧快照覆盖。
func (st *AppState) updateSubscription(ctx context.Context, id, name, address string) (*Subscription, int, error) {
	st.subscriptionMu.Lock()
	defer st.subscriptionMu.Unlock()
	st.mu.Lock()
	var previous *Subscription
	for _, s := range st.Subscriptions {
		if s.ID == id && id != "" {
			copy := *s
			previous = &copy
			break
		}
	}
	if id != "" && previous == nil {
		st.mu.Unlock()
		return nil, 0, fmt.Errorf("订阅不存在")
	}
	if previous != nil {
		name, address = previous.Name, previous.URL
	}
	u, err := subscriptionURL(address)
	if err != nil {
		st.mu.Unlock()
		return nil, 0, err
	}
	for _, s := range st.Subscriptions {
		if s.URL == u.String() && s.ID != id {
			st.mu.Unlock()
			return nil, 0, fmt.Errorf("该订阅已添加，请使用更新按钮")
		}
	}
	st.mu.Unlock()
	parsed, err := fetchSubscription(ctx, u.String())
	if err != nil {
		if previous != nil {
			st.mu.Lock()
			for i, s := range st.Subscriptions {
				if s.ID == id {
					copy := *s
					copy.LastError = err.Error()
					st.Subscriptions[i] = &copy
					break
				}
			}
			saveErr := st.saveLocked()
			st.mu.Unlock()
			if saveErr != nil {
				return nil, 0, fmt.Errorf("订阅更新失败，且错误状态无法保存")
			}
		}
		return nil, 0, err
	}
	if id == "" {
		id = newID()
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = u.Hostname()
	}
	if len([]rune(name)) > 80 {
		return nil, 0, fmt.Errorf("订阅名称最多 80 个字符")
	}
	next := &Subscription{ID: id, Name: name, URL: u.String(), Format: parsed.Format, UpdatedAt: time.Now().UTC().Format(time.RFC3339), Warnings: parsed.Warnings, Skipped: parsed.Skipped}
	st.mu.Lock()
	defer st.mu.Unlock()
	oldNodes, oldSubs := st.Nodes, st.Subscriptions
	exact := map[string]*Node{}
	locations := map[string][]*Node{}
	for _, n := range st.Nodes {
		if n.SubscriptionID != id {
			continue
		}
		exact[nodeFingerprint(n)] = n
		locations[nodeLocation(n)] = append(locations[nodeLocation(n)], n)
	}
	// 先预留所有精确匹配，再匹配唯一的同名同地址节点；后者支持提供商轮换密码。
	// 两阶段匹配避免同地址多账号节点误用彼此的端口与 ID。
	matched := map[*Node]*Node{}
	used := map[string]bool{}
	for _, n := range parsed.Nodes {
		if old := exact[nodeFingerprint(n)]; old != nil {
			matched[n] = old
			used[old.ID] = true
		}
	}
	updated := make(map[string]*Node, len(parsed.Nodes))
	for _, n := range parsed.Nodes {
		if matched[n] == nil {
			if candidates := locations[nodeLocation(n)]; len(candidates) == 1 && !used[candidates[0].ID] {
				matched[n] = candidates[0]
				used[candidates[0].ID] = true
			}
		}
		if old := matched[n]; old != nil {
			n.ID, n.Port, n.Disabled = old.ID, old.Port, old.Disabled
		}
		n.SubscriptionID = id
		updated[n.ID] = n
	}
	// 已匹配节点沿用原列表位置，新增候选放在末尾。这样更新其它订阅或仅增加未启用
	// 节点时，不会改变运行配置的顺序，也不会产生无意义的“需要重启”提示。
	nodes := make([]*Node, 0, len(st.Nodes)+len(parsed.Nodes))
	for _, n := range st.Nodes {
		if n.SubscriptionID != id {
			nodes = append(nodes, n)
		} else if replacement := updated[n.ID]; replacement != nil {
			nodes = append(nodes, replacement)
			delete(updated, n.ID)
		}
	}
	for _, n := range parsed.Nodes {
		if updated[n.ID] != nil {
			nodes = append(nodes, n)
		}
	}
	subs := append([]*Subscription(nil), st.Subscriptions...)
	found := false
	for i, s := range subs {
		if s.ID == id {
			subs[i] = next
			found = true
			break
		}
	}
	if !found {
		subs = append(subs, next)
	}
	st.Nodes, st.Subscriptions = nodes, subs
	if err := st.saveLocked(); err != nil {
		st.Nodes, st.Subscriptions = oldNodes, oldSubs
		return nil, 0, fmt.Errorf("保存订阅失败: %w", err)
	}
	return next, len(parsed.Nodes), nil
}

func (st *AppState) deleteSubscription(id string) error {
	st.subscriptionMu.Lock()
	defer st.subscriptionMu.Unlock()
	st.mu.Lock()
	defer st.mu.Unlock()
	oldNodes, oldSubs := st.Nodes, st.Subscriptions
	var subs []*Subscription
	var nodes []*Node
	found := false
	for _, s := range st.Subscriptions {
		if s.ID == id {
			found = true
		} else {
			subs = append(subs, s)
		}
	}
	if !found {
		return fmt.Errorf("订阅不存在")
	}
	for _, n := range st.Nodes {
		if n.SubscriptionID != id {
			nodes = append(nodes, n)
		}
	}
	st.Nodes, st.Subscriptions = nodes, subs
	if err := st.saveLocked(); err != nil {
		st.Nodes, st.Subscriptions = oldNodes, oldSubs
		return err
	}
	return nil
}

// 批量启用独立于表格的临时勾选，跨来源选择保存后仍有效；停用节点保留端口以便下次复用。
func (st *AppState) setNodesEnabled(ids []string, enabled bool) (int, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	chosen := map[string]bool{}
	for _, id := range ids {
		chosen[id] = true
	}
	oldNodes := st.Nodes
	nodes := append([]*Node(nil), st.Nodes...)
	count := 0
	for i, n := range nodes {
		if chosen[n.ID] {
			copy := *n
			copy.Disabled = !enabled
			copy.DelayMs = 0
			nodes[i] = &copy
			count++
		}
	}
	if count == 0 {
		return 0, fmt.Errorf("请先选择节点")
	}
	st.Nodes = nodes
	if err := st.saveLocked(); err != nil {
		st.Nodes = oldNodes
		return 0, err
	}
	return count, nil
}

// 调用方持有 st.mu；只把实际参与运行的配置生成摘要，供界面识别“需要重启”。
// 订阅更新可能只改变密码、TLS 或传输选项，单比较名称与端口会漏掉这些变更。
func configurationRevision(st *AppState) string {
	var nodes []any
	for _, n := range st.Nodes {
		if !n.Disabled {
			nodes = append(nodes, []any{n.ID, n.Name, n.Port, n.ParseErr, n.Proxy, n.Xray})
		}
	}
	raw, _ := json.Marshal([]any{st.Settings, nodes})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
