package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testState(t *testing.T) *AppState {
	t.Helper()
	return &AppState{Settings: Settings{BasePort: 20001}, file: filepath.Join(t.TempDir(), "state.json")}
}

func TestUniqueProxyNames(t *testing.T) {
	// 原来的重名循环对“已有名 #序号”会永远生成同一个名字，此用例覆盖该组合。
	st := testState(t)
	for i, name := range []string{"edge", "edge #3", "edge", "edge"} {
		st.Nodes = append(st.Nodes, &Node{Name: name, Port: 21001 + i, Proxy: map[string]any{"name": name, "type": "direct"}})
	}
	raw, err := buildMihomoConfig(st)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Proxies []map[string]any `json:"proxies"`
	}
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range cfg.Proxies {
		name := p["name"].(string)
		if seen[name] {
			t.Fatalf("duplicate %s", name)
		}
		seen[name] = true
	}
}

func TestPortValidation(t *testing.T) {
	st := testState(t)
	st.Nodes = []*Node{{Name: "xhttp", Port: 20001, Core: "xray"}, {Name: "other", Port: 30001}}
	if err := st.validatePorts(); err == nil {
		t.Fatal("bridge port conflict accepted")
	}
	st.Nodes[1].Port = 20001
	if err := st.validatePorts(); err == nil {
		t.Fatal("duplicate port accepted")
	}
	st.Nodes[1].Port = 55536
	if err := st.validatePorts(); err == nil {
		t.Fatal("out of range accepted")
	}
}

func TestAutomaticPortReservations(t *testing.T) {
	st := testState(t)
	st.Settings.BasePort = 30001
	st.Nodes = []*Node{{Name: "existing-xray", Port: 20001, Core: "xray"}, {Name: "new"}}
	count, err := st.AutoAssignPorts()
	if err != nil || count != 1 || st.Nodes[1].Port != 30002 {
		t.Fatalf("assigned a reserved bridge port: count=%d, err=%v, port=%d", count, err, st.Nodes[1].Port)
	}
	st = testState(t)
	st.Settings.BasePort = 55535
	st.Nodes = []*Node{{Name: "first"}, {Name: "second"}}
	if _, err = st.AutoAssignPorts(); err == nil || st.Nodes[0].Port != 0 || st.Nodes[1].Port != 0 {
		t.Fatal("exhausted range left an invalid or partial assignment")
	}
}

func TestStatePersistence(t *testing.T) {
	t.Setenv("MPP_DATA_DIR", t.TempDir())
	st := LoadState()
	st.Settings.BasePort = 24001
	node, err := ParseLink("vless://00000000-0000-0000-0000-000000000000@example.com:443?security=tls&type=ws#sample")
	if err != nil {
		t.Fatal(err)
	}
	st.Nodes = []*Node{node}
	if err = st.Save(); err != nil {
		t.Fatal(err)
	}
	restored := LoadState()
	if len(restored.Nodes) != 1 || restored.Nodes[0].Server != "example.com" || restored.Settings.BasePort != 24001 {
		t.Fatal("state round trip failed")
	}
}

func TestLocalRequestGuard(t *testing.T) {
	handler := localOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, tc := range []struct {
		method, path, host, origin string
		want                       int
	}{
		{"GET", "/api/state", "127.0.0.1:23456", "", 204},
		{"POST", "/api/start", "127.0.0.1:23456", "http://127.0.0.1:23456", 204},
		{"POST", "/api/start", "127.0.0.1:23456", "https://evil.example", 403},
		{"POST", "/api/start", "evil.example:23456", "", 403},
		{"GET", "/api/start", "127.0.0.1:23456", "", 405},
	} {
		req := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		req.Header.Set("Origin", tc.origin)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%+v: status %d", tc, rec.Code)
		}
	}
}

func TestBundledCoreRepair(t *testing.T) {
	if _, err := readCoreManifest(); err != nil {
		t.Skip("prepare embedded cores for this platform first")
	}
	t.Setenv("MPP_DATA_DIR", t.TempDir())
	path, err := resolveBundledCore("mihomo")
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("corrupt"), 0o700); err != nil {
		t.Fatal(err)
	}
	repaired, err := resolveBundledCore("mihomo")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(repaired)
	if err != nil {
		t.Fatal(err)
	}
	if digest(data) != digest(original) {
		t.Fatal("corrupted core was not repaired")
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

func TestEmbeddedProxyLifecycle(t *testing.T) {
	if os.Getenv("MPP_INTEGRATION") != "1" {
		t.Skip("set MPP_INTEGRATION=1 to run real-engine tests")
	}
	t.Setenv("MPP_DATA_DIR", t.TempDir())
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "proxy-test-ok") }))
	defer origin.Close()
	// 本机上游代理把 CONNECT 原样转发给测试服务器，无需真实节点凭据或外部网络。
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		buf.Flush()
		go func() { defer conn.Close(); defer remote.Close(); io.Copy(remote, buf) }()
		io.Copy(conn, remote)
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)
	_, portString, _ := net.SplitHostPort(upURL.Host)
	var upstreamPort int
	json.Unmarshal([]byte(portString), &upstreamPort)
	// 外部端口为 Xray 桥接预留 10000；重试临时端口以避开超界与意外冲突。
	p1, p2 := freePort(t), freePort(t)
	for p2 > 55535 || p2 == p1 || p2+10000 == p1 {
		p2 = freePort(t)
	}
	for p1 > 55535 || p1 == p2 || p1 == p2+10000 {
		p1 = freePort(t)
	}
	st := testState(t)
	st.Nodes = []*Node{
		{Name: "mihomo-local", Port: p1, Proxy: map[string]any{"name": "mihomo-local", "type": "http", "server": "127.0.0.1", "port": upstreamPort}},
		{Name: "xray-local", Port: p2, Core: "xray", Xray: map[string]any{"protocol": "freedom", "settings": map[string]any{}}},
	}
	manager := &CoreManager{}
	defer manager.Stop()
	check := func(stage string) {
		for _, port := range []int{p1, p2} {
			for _, scheme := range []string{"http", "socks5"} {
				proxy, _ := url.Parse(scheme + "://127.0.0.1:" + itoa(port))
				transport := &http.Transport{Proxy: http.ProxyURL(proxy)}
				client := &http.Client{Transport: transport, Timeout: 5e9}
				response, err := client.Get(origin.URL)
				if err != nil {
					t.Fatalf("%s: %s port %d: %v\n%s", stage, scheme, port, err, strings.Join(manager.Logs(), "\n"))
				}
				body, _ := io.ReadAll(response.Body)
				response.Body.Close()
				transport.CloseIdleConnections()
				if string(body) != "proxy-test-ok" {
					t.Fatalf("%s: %s port %d, status %d, incorrect proxy response: %q\n%s", stage, scheme, port, response.StatusCode, body, strings.Join(manager.Logs(), "\n"))
				}
			}
		}
	}
	if err := manager.Start(st); err != nil {
		t.Fatal(err)
	}
	check("first start")
	if err := manager.Start(st); err != nil {
		t.Fatalf("restart: %v", err)
	}
	check("normal restart")
	// 模拟 Xray 意外退出：服务必须变为停止，随后立即重启应等待旧的 mihomo 释放端口。
	manager.mu.Lock()
	xrayProcess := manager.cmdXray.cmd.Process
	manager.mu.Unlock()
	if err := xrayProcess.Kill(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for manager.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if manager.IsRunning() {
		t.Fatal("unexpected core exit did not update running state")
	}
	if err := manager.Start(st); err != nil {
		t.Fatalf("restart after unexpected exit: %v", err)
	}
	check("restart after unexpected exit")
	manager.Stop()
	if manager.IsRunning() {
		t.Fatal("stop left running state")
	}
	for _, port := range []int{p1, p2, p2 + 10000} {
		ln, err := net.Listen("tcp", "127.0.0.1:"+itoa(port))
		if err != nil {
			t.Errorf("port not released: %d: %v", port, err)
		} else {
			ln.Close()
		}
	}
	// 已被其它程序占用的端口必须导致启动失败，不能把其它服务当作就绪的内核。
	blocker, err := net.Listen("tcp", "127.0.0.1:"+itoa(p1))
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	if err = manager.Start(st); err == nil {
		t.Fatal("occupied port accepted")
	}
}
