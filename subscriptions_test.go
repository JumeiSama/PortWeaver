package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const subscriptionVless = "vless://00000000-0000-0000-0000-000000000000@vless.example.com:443?security=tls&type=ws&path=%2F#Shared"
const subscriptionClash = `proxies:
  - name: Shared
    type: trojan
    server: trojan.example.com
    port: 443
    password: "example-password"
    sni: tls.example.com
    network: ws
    ws-opts:
      path: /proxy
      headers:
        Host: edge.example.com
  - name: Shadowsocks
    type: ss
    server: ss.example.com
    port: "8388"
    cipher: aes-128-gcm
    password: "another-password"
    plugin: v2ray-plugin
    plugin-opts:
      mode: websocket
      tls: true
      host: ss.example.com
      path: /websocket
`

func TestSubscriptionFormats(t *testing.T) {
	rawJSON := `{"proxies":[{"name":"json","type":"trojan","server":"example.com","port":443,"password":"x","ws-opts":{"path":"https://example.com/path"}}]}`
	for _, tc := range []struct {
		name, body, format string
		count              int
	}{
		{"clash", subscriptionClash, "Clash", 2},
		{"JSON is YAML", rawJSON, "Clash", 1},
		{"plain with comments", "\ufeff# test\r\n" + subscriptionVless + "\r\n", "URI", 1},
		{"base64", base64.StdEncoding.EncodeToString([]byte(subscriptionVless)), "Base64", 1},
		{"url base64", base64.RawURLEncoding.EncodeToString([]byte(subscriptionVless)), "Base64", 1},
		{"wrapped base64", base64.StdEncoding.EncodeToString([]byte(subscriptionVless))[:24] + "\n" + base64.StdEncoding.EncodeToString([]byte(subscriptionVless))[24:], "Base64", 1},
		{"raw list", strings.TrimPrefix(strings.ReplaceAll(subscriptionClash, "\n  ", "\n"), "proxies:\n"), "Clash", 2},
		{"partial and duplicate", subscriptionVless + "\nssr://unsupported\n" + strings.Replace(subscriptionVless, "#Shared", "#renamed", 1), "URI", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := parseSubscription([]byte(tc.body))
			if err != nil || c.Format != tc.format || len(c.Nodes) != tc.count {
				t.Fatalf("format/count mismatch: %+v %v", c, err)
			}
			for _, n := range c.Nodes {
				if !n.Disabled {
					t.Fatal("candidate unexpectedly enabled")
				}
			}
			if tc.name == "clash" {
				opts := c.Nodes[0].Proxy["ws-opts"].(map[string]any)
				if opts["path"] != "/proxy" || c.Nodes[1].Config["plugin"] != "v2ray-plugin" {
					t.Fatal("lost native transport/plugin options")
				}
			}
			if tc.name == "partial and duplicate" && c.Skipped != 2 {
				t.Fatal("incorrect skipped count")
			}
		})
	}
	for _, body := range []string{"", "<html>login</html>", "proxies: []", "proxy-providers: {a: {url: https://example.com}}", "proxies: {}", "proxies: []\n---\nproxies: []", "proxies:\n - {type: direct, name: DIRECT}", "proxies:\n - {name: broken, type: trojan, server: x, port: 99999, password: x}", "proxies:\n - {name: chained, type: trojan, server: x, port: 443, password: x, dialer-proxy: other}"} {
		if _, err := parseSubscription([]byte(body)); err == nil {
			t.Fatalf("invalid content accepted: %q", body)
		}
	}
}

// 多个订阅允许同名节点；更新只替换自己的快照，选择和端口跨进程重启仍然有效。
func TestSubscriptionSelectionRefreshAndPersistence(t *testing.T) {
	var mu sync.Mutex
	bodyA, bodyB := subscriptionClash, subscriptionVless
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.WriteHeader(status)
		if r.URL.Path == "/a" {
			fmt.Fprint(w, bodyA)
		} else {
			fmt.Fprint(w, bodyB)
		}
	}))
	defer server.Close()
	st := testState(t)
	a, _, err := st.updateSubscription(context.Background(), "", "Subscription A", server.URL+"/a?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := st.updateSubscription(context.Background(), "", "Subscription B", server.URL+"/b")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.updateSubscription(context.Background(), "", "duplicate", server.URL+"/a?token=secret"); err == nil {
		t.Fatal("duplicate subscription accepted")
	}
	idA, idB := st.Nodes[0].ID, st.Nodes[2].ID
	if _, err = st.setNodesEnabled([]string{idA, idB}, true); err != nil {
		t.Fatal(err)
	}
	if count, err := st.AutoAssignPorts(); err != nil || count != 2 || st.Nodes[1].Port != 0 {
		t.Fatalf("candidates were assigned ports: %d, %v", count, err)
	}
	portA, portB := st.Nodes[0].Port, st.Nodes[2].Port
	assertCombined := func(state *AppState) {
		t.Helper()
		raw, err := buildMihomoConfig(state)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Proxies   []map[string]any `json:"proxies"`
			Listeners []map[string]any `json:"listeners"`
		}
		if err = json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		if len(cfg.Proxies) != 2 || len(cfg.Listeners) != 2 || cfg.Proxies[0]["name"] == cfg.Proxies[1]["name"] {
			t.Fatalf("mixed subscriptions lost nodes or duplicate names: %s", raw)
		}
		if err := state.validatePorts(); err != nil {
			t.Fatal(err)
		}
	}
	assertCombined(st)
	restored := loadStateAt(st.file, "")
	if len(restored.Subscriptions) != 2 || restored.Nodes[0].Disabled || !restored.Nodes[1].Disabled || restored.Nodes[2].Port != portB {
		t.Fatal("subscription state round trip lost settings")
	}
	assertCombined(restored)
	// 仅改变候选列表不影响已启用配置；同时覆盖跨订阅顺序保持，避免误报需要重启。
	beforeCandidates := configurationRevision(st)
	mu.Lock()
	bodyA += "  - {name: Candidate, type: trojan, server: candidate.example.com, port: 443, password: unused}\n"
	mu.Unlock()
	if _, _, err = st.updateSubscription(context.Background(), a.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	if configurationRevision(st) != beforeCandidates || !st.Nodes[3].Disabled || st.Nodes[2].ID != idB {
		t.Fatal("candidate refresh changed active configuration or node order")
	}
	mu.Lock()
	bodyA = subscriptionClash
	mu.Unlock()
	if _, _, err = st.updateSubscription(context.Background(), a.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	// 修改备注走精确身份匹配；轮换密码走唯一同名同地址匹配，均保留选择与端口。
	mu.Lock()
	bodyA = strings.Replace(bodyA, "name: Shared", "name: Renamed", 1)
	mu.Unlock()
	if _, _, err = st.updateSubscription(context.Background(), a.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	var first *Node
	for _, n := range st.Nodes {
		if n.ID == idA {
			first = n
		}
	}
	if first == nil || first.Name != "Renamed" || first.Port != portA || first.Disabled {
		t.Fatal("rename reset selection or port")
	}
	before := configurationRevision(st)
	mu.Lock()
	bodyA = strings.Replace(bodyA, "example-password", "rotated-password", 1)
	mu.Unlock()
	if _, _, err = st.updateSubscription(context.Background(), a.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	for _, n := range st.Nodes {
		if n.ID == idA {
			first = n
		}
	}
	if first.Proxy["password"] != "rotated-password" || first.Disabled || first.Port != portA || configurationRevision(st) == before {
		t.Fatal("credential rotation lost settings or restart signal")
	}
	mu.Lock()
	status = 403
	mu.Unlock()
	if _, _, err = st.updateSubscription(context.Background(), a.ID, "", ""); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("failed download accepted or URL leaked")
	}
	if len(st.Nodes) != 3 || st.Subscriptions[0].LastError == "" {
		t.Fatal("download failure destroyed last snapshot")
	}
	mu.Lock()
	status = 200
	bodyA = "<html>expired</html>"
	mu.Unlock()
	if _, _, err = st.updateSubscription(context.Background(), a.ID, "", ""); err == nil || len(st.Nodes) != 3 {
		t.Fatal("invalid update replaced old snapshot")
	}
	if err = st.deleteSubscription(a.ID); err != nil {
		t.Fatal(err)
	}
	if len(st.Subscriptions) != 1 || st.Subscriptions[0].ID != b.ID || len(st.Nodes) != 1 || st.Nodes[0].ID != idB || st.Nodes[0].Port != portB {
		t.Fatal("deleting A affected B")
	}
}

func TestSubscriptionDownloadLimitsAndErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			fmt.Fprint(w, strings.Repeat("x", maxSubscriptionBytes+1))
		case "/redirect":
			http.Redirect(w, r, "/redirect", http.StatusFound)
		case "/error":
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, "private-provider-content")
		default:
			fmt.Fprint(w, subscriptionVless)
		}
	}))
	defer server.Close()
	for _, address := range []string{"file:///etc/passwd", "ftp://example.com", "https://user:password@example.com", server.URL + "/large", server.URL + "/redirect", server.URL + "/error"} {
		_, err := fetchSubscription(context.Background(), address)
		if err == nil || strings.Contains(err.Error(), "private-provider-content") || strings.Contains(err.Error(), "password") {
			t.Fatalf("unsafe/invalid download: %s %v", address, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fetchSubscription(ctx, server.URL); err == nil {
		t.Fatal("cancelled request succeeded")
	}
}

// 状态写入失败时回滚整个导入／启用／删除，避免界面与重启后的配置不一致。
func TestSubscriptionAtomicPersistence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, subscriptionVless) }))
	defer server.Close()
	st := testState(t)
	sub, _, err := st.updateSubscription(context.Background(), "", "test", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(t.TempDir(), "file")
	if err = os.WriteFile(blocker, []byte("block"), 0600); err != nil {
		t.Fatal(err)
	}
	st.file = filepath.Join(blocker, "state.json")
	if _, err = st.setNodesEnabled([]string{st.Nodes[0].ID}, true); err == nil || !st.Nodes[0].Disabled {
		t.Fatal("enable not rolled back")
	}
	if err = st.deleteSubscription(sub.ID); err == nil || len(st.Nodes) != 1 || len(st.Subscriptions) != 1 {
		t.Fatal("delete not rolled back")
	}
	if _, _, err = st.updateSubscription(context.Background(), "", "other", server.URL+"/other"); err == nil || len(st.Nodes) != 1 || len(st.Subscriptions) != 1 {
		t.Fatal("add not rolled back")
	}
}

func TestDisabledNodesAreExcludedFromBothEngines(t *testing.T) {
	st := testState(t)
	normal, _ := ParseLink(subscriptionVless)
	xhttp, _ := ParseLink(strings.Replace(subscriptionVless, "type=ws", "type=xhttp", 1))
	normal.Port = 22001
	xhttp.Disabled = true
	st.Nodes = []*Node{normal, xhttp}
	if err := st.validatePorts(); err != nil {
		t.Fatal("disabled unassigned node blocked start:", err)
	}
	if _, has, err := buildXrayConfig(st); err != nil || has {
		t.Fatal("disabled XHTTP launched Xray")
	}
	data, err := buildMihomoConfig(st)
	if err != nil || strings.Contains(string(data), "socks5") {
		t.Fatal("disabled XHTTP emitted bridge")
	}
}

// 用两个真正的本机上游分别计数，验证两个订阅的同名节点不会错误地共享同一出口。
func TestSubscriptionMixedForwarding(t *testing.T) {
	if os.Getenv("MPP_INTEGRATION") != "1" {
		t.Skip("set MPP_INTEGRATION=1 for real forwarding")
	}
	t.Setenv("MPP_DATA_DIR", t.TempDir())
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "mixed-subscriptions-ok") }))
	defer origin.Close()
	var mu sync.Mutex
	counts := [2]int{}
	newUpstream := func(index int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodConnect {
				http.Error(w, "CONNECT required", 400)
				return
			}
			remote, err := net.Dial("tcp", r.Host)
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				remote.Close()
				return
			}
			mu.Lock()
			counts[index]++
			mu.Unlock()
			buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
			buf.Flush()
			go func() { defer conn.Close(); defer remote.Close(); io.Copy(remote, buf) }()
			io.Copy(conn, remote)
		}))
	}
	a, b := newUpstream(0), newUpstream(1)
	defer a.Close()
	defer b.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstream := a
		if r.URL.Path == "/b" {
			upstream = b
		}
		_, p, _ := net.SplitHostPort(upstream.Listener.Addr().String())
		fmt.Fprintf(w, "proxies:\n - {name: same-name, type: http, server: 127.0.0.1, port: %s}\n - {name: disabled, type: trojan, server: offline.example.com, port: 443, password: unused}\n", p)
	}))
	defer provider.Close()
	st := testState(t)
	for _, path := range []string{"/a", "/b"} {
		if _, _, err := st.updateSubscription(context.Background(), "", path, provider.URL+path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.setNodesEnabled([]string{st.Nodes[0].ID, st.Nodes[2].ID}, true); err != nil {
		t.Fatal(err)
	}
	// 集成测试使用空闲端口，避免与用户正在运行的代理或界面验证服务争用默认端口。
	ports := map[int]bool{}
	for _, n := range st.Nodes {
		if n.Disabled {
			continue
		}
		port := freePort(t)
		for port > 55535 || ports[port] {
			port = freePort(t)
		}
		n.Port, ports[port] = port, true
	}
	manager := &CoreManager{}
	defer manager.Stop()
	if err := manager.Start(st); err != nil {
		t.Fatal(err)
	}
	for _, n := range st.Nodes {
		if n.Disabled {
			continue
		}
		for _, scheme := range []string{"http", "socks5"} {
			proxy, _ := url.Parse(fmt.Sprintf("%s://127.0.0.1:%d", scheme, n.Port))
			transport := &http.Transport{Proxy: http.ProxyURL(proxy)}
			client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
			resp, err := client.Get(origin.URL)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			transport.CloseIdleConnections()
			if string(body) != "mixed-subscriptions-ok" {
				t.Fatalf("wrong forwarding response: %q", body)
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if counts[0] != 2 || counts[1] != 2 {
		t.Fatalf("node routed to wrong subscription: %v", counts)
	}
}
