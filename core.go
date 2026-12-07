package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CoreManager 负责生成内核配置、启动/停止内核进程、收集运行日志。
// 应用采用双内核架构：
//   - mihomo：承载常规协议节点，并提供所有对外的 mixed(http+socks) 监听端口
//   - xray：仅在存在 xhttp 节点时启动，在内部端口提供 socks 入站，由 mihomo 桥接
//
// coreProcess 的 done 在 Wait 完成后关闭，停止时可等待进程真正退出、释放端口。
type coreProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
}

type CoreManager struct {
	opMu      sync.Mutex // 串行化启停，避免双击或并发 API 启动两套内核。
	mu        sync.Mutex
	cmdMihomo *coreProcess
	cmdXray   *coreProcess
	logs      []string
	running   bool
}

const maxLogLines = 500

var core = &CoreManager{}

// internalPort 计算 xray 节点的内部桥接端口：对外端口 + 10000
func internalPort(port int) int {
	return port + 10000
}

// appendLog 向日志缓冲追加一行，超出上限时丢弃最旧的
func (c *CoreManager) appendLog(line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs = append(c.logs, time.Now().Format("15:04:05 ")+line)
	if len(c.logs) > maxLogLines {
		c.logs = c.logs[len(c.logs)-maxLogLines:]
	}
}

// Logs 返回日志缓冲的副本
func (c *CoreManager) Logs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.logs))
	copy(out, c.logs)
	return out
}

// IsRunning 返回服务是否在运行（以 mihomo 进程为准）
func (c *CoreManager) IsRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// buildMihomoConfig 根据节点列表生成 mihomo 配置。
// 每个节点对应一个 mixed 类型的 listener（同端口同时支持 socks5 和 http 代理），
// listener 通过 proxy 字段直接绑定到对应节点出站。
// xray 节点在 mihomo 侧表现为一个指向内部桥接端口的 socks5 出站。
// 注意：JSON 是 YAML 的合法子集，用标准库 json 序列化后直接写成 .yaml 即可，无需第三方 YAML 库。
func buildMihomoConfig(st *AppState, readinessPort ...int) ([]byte, error) {
	st.mu.Lock()
	defer st.mu.Unlock()

	listen := "127.0.0.1"
	if st.Settings.AllowLan {
		listen = "0.0.0.0"
	}
	var proxies []map[string]any
	var listeners []map[string]any
	usedNames := map[string]bool{}
	for i, n := range st.Nodes {
		if n.Disabled || n.ParseErr != "" || n.Port <= 0 {
			continue
		}
		// 组装该节点的 mihomo 出站配置
		proxy := map[string]any{}
		if n.Core == "xray" {
			// xhttp 节点：mihomo 通过 socks5 桥接到 xray 的内部入站端口
			proxy["type"] = "socks5"
			proxy["server"] = "127.0.0.1"
			proxy["port"] = internalPort(n.Port)
			proxy["udp"] = true
			proxy["name"] = n.Name
		} else {
			if n.Proxy == nil {
				continue
			}
			for k, v := range n.Proxy {
				proxy[k] = v
			}
		}
		// 显示名称可以来自订阅更新或用户编辑；跨订阅同名时仍须产生唯一的出站名。
		proxy["name"] = n.Name
		// mihomo 要求代理名称唯一，重名时追加序号
		name := fmt.Sprintf("%v", proxy["name"])
		for suffix := i + 1; usedNames[name]; suffix++ {
			name = fmt.Sprintf("%s #%d", proxy["name"], suffix)
		}
		usedNames[name] = true
		proxy["name"] = name

		proxies = append(proxies, proxy)
		listeners = append(listeners, map[string]any{
			"name":   fmt.Sprintf("listener-%d", n.Port),
			"type":   "mixed",
			"port":   n.Port,
			"listen": listen,
			"proxy":  name,
		})
	}
	if len(proxies) == 0 {
		return nil, fmt.Errorf("没有已启用的可用节点，请先选择节点并启用")
	}
	if len(readinessPort) > 0 {
		// 这个独立的回环入口只用于启动自检，不改动任何节点的出站策略。
		listeners = append(listeners, map[string]any{
			"name": "mpp-startup-check", "type": "http", "listen": "127.0.0.1",
			"port": readinessPort[0], "proxy": "DIRECT",
		})
	}
	cfg := map[string]any{
		"mode":      "global",
		"log-level": "info",
		"ipv6":      true,
		"proxies":   proxies,
		"listeners": listeners,
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// buildXrayConfig 为所有 xhttp 节点生成 xray 配置；没有 xhttp 节点时返回 (nil, false)。
// 结构：每个节点一个内部 socks 入站（仅监听 127.0.0.1），
// 通过 routing 的 inboundTag 规则一对一绑定到对应的 outbound。
func buildXrayConfig(st *AppState) ([]byte, bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()

	var inbounds []map[string]any
	var outbounds []map[string]any
	var rules []map[string]any
	for _, n := range st.Nodes {
		if n.Disabled || n.ParseErr != "" || n.Core != "xray" || n.Port <= 0 || n.Xray == nil {
			continue
		}
		inTag := fmt.Sprintf("in-%d", n.Port)
		outTag := fmt.Sprintf("out-%d", n.Port)
		inbounds = append(inbounds, map[string]any{
			"tag":      inTag,
			"listen":   "127.0.0.1",
			"port":     internalPort(n.Port),
			"protocol": "socks",
			"settings": map[string]any{"auth": "noauth", "udp": true},
		})
		// 复制 outbound 并打上 tag
		outbound := map[string]any{}
		for k, v := range n.Xray {
			outbound[k] = v
		}
		outbound["tag"] = outTag
		outbounds = append(outbounds, outbound)
		rules = append(rules, map[string]any{
			"type":        "field",
			"inboundTag":  []string{inTag},
			"outboundTag": outTag,
		})
	}
	if len(inbounds) == 0 {
		return nil, false, nil
	}
	cfg := map[string]any{
		"log":       map[string]any{"loglevel": "warning"},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"routing":   map[string]any{"rules": rules},
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	return data, true, err
}

// spawnCore 在启动日志协程前登记进程，避免内核立即退出时出现“已退出却仍运行”的竞态。
func (c *CoreManager) spawnCore(name, path string, args ...string) (*coreProcess, error) {
	cmd := exec.Command(path, args...)
	hideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err = cmd.Start(); err != nil {
		stdout.Close()
		return nil, fmt.Errorf("%s 启动失败: %w", name, err)
	}
	p := &coreProcess{cmd: cmd, done: make(chan struct{})}
	c.mu.Lock()
	if name == "mihomo" {
		c.cmdMihomo = p
	} else {
		c.cmdXray = p
	}
	c.mu.Unlock()
	c.appendLog(fmt.Sprintf("[应用] %s 内核已启动 (PID %d)", name, cmd.Process.Pid))
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			c.appendLog("[" + name + "] " + scanner.Text())
		}
		err := cmd.Wait()
		// 只修改属于这个进程的状态，旧内核的退出回调不能清除重启后的新进程。
		c.mu.Lock()
		current := c.cmdMihomo == p || c.cmdXray == p
		var peer *coreProcess
		if current {
			c.running = false
			if name == "mihomo" {
				c.cmdMihomo = nil
				peer = c.cmdXray
			} else {
				c.cmdXray = nil
				peer = c.cmdMihomo
			}
		}
		c.mu.Unlock()
		// 双内核是一组：任一意外退出时终止另一方。保留对方指针直至其退出，
		// 使紧接着的重启仍能等待它释放端口，避免重启偶发报“端口占用”。
		if peer != nil {
			_ = peer.cmd.Process.Kill()
		}
		c.appendLog(fmt.Sprintf("[应用] %s 已退出: %v", name, err))
		close(p.done)
	}()
	return p, nil
}

// Start 使用一致的节点快照生成配置，用户编辑不会与启动流程争用节点字段。
func (c *CoreManager) Start(st *AppState) error {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.stopLocked()
	st.mu.Lock()
	snapshot := &AppState{Settings: st.Settings}
	for _, n := range st.Nodes {
		copy := *n
		snapshot.Nodes = append(snapshot.Nodes, &copy)
	}
	st.mu.Unlock()
	if err := snapshot.validatePorts(); err != nil {
		return err
	}
	probe, err := newCoreReadiness(snapshot)
	if err != nil {
		return err
	}
	defer probe.close()
	mihomoCfg, err := buildMihomoConfig(snapshot, probe.port)
	if err != nil {
		return err
	}
	xrayCfg, hasXray, err := buildXrayConfig(snapshot)
	if err != nil {
		return err
	}
	corePath, err := resolveBundledCore("mihomo")
	if err != nil {
		return err
	}
	var xrayPath string
	if hasXray {
		xrayPath, err = resolveBundledCore("xray")
		if err != nil {
			return err
		}
	}
	// 提前检查监听端口，避免内核遇到占用仍继续运行，界面却误报服务已就绪。
	for _, n := range snapshot.Nodes {
		if n.Disabled || n.ParseErr != "" {
			continue
		}
		ports := []int{n.Port}
		if n.Core == "xray" {
			ports = append(ports, internalPort(n.Port))
		}
		for _, port := range ports {
			listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				return fmt.Errorf("端口 %d 已被占用: %w", port, err)
			}
			listener.Close()
		}
	}
	runtimeDir := filepath.Join(appDataDir(), "runtime")
	mihomoCfgPath := filepath.Join(runtimeDir, "config.yaml")
	if err = writePrivateFile(mihomoCfgPath, mihomoCfg); err != nil {
		return err
	}
	c.mu.Lock()
	c.logs = nil
	c.mu.Unlock()
	success := false
	defer func() {
		if !success {
			c.stopLocked()
		}
	}()
	var processes []*coreProcess
	if hasXray {
		xrayCfgPath := filepath.Join(runtimeDir, "xray.json")
		if err = writePrivateFile(xrayCfgPath, xrayCfg); err != nil {
			return err
		}
		p, err := c.spawnCore("xray", xrayPath, "run", "-c", xrayCfgPath)
		if err != nil {
			return err
		}
		processes = append(processes, p)
	}
	// 直到子进程即将绑定端口才释放预留，缩短临时端口被其他应用抢占的窗口。
	probe.reservation.Close()
	p, err := c.spawnCore("mihomo", corePath, "-d", runtimeDir, "-f", mihomoCfgPath)
	if err != nil {
		return err
	}
	processes = append(processes, p)
	// 等待所有对外和桥接端口，而不是固定 sleep；慢机器可等待，配置错误会及时反馈。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, proc := range processes {
			select {
			case <-proc.done:
				return fmt.Errorf("内核退出，请检查日志: %s", strings.Join(c.Logs(), "\n"))
			default:
			}
		}
		ready := true
		for _, n := range snapshot.Nodes {
			if n.Disabled || n.ParseErr != "" {
				continue
			}
			ports := []int{n.Port}
			if n.Core == "xray" {
				ports = append(ports, internalPort(n.Port))
			}
			for _, port := range ports {
				conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 80*time.Millisecond)
				if err != nil {
					ready = false
				} else {
					conn.Close()
				}
			}
		}
		if ready && probe.ready() {
			c.mu.Lock()
			c.running = c.cmdMihomo != nil && (!hasXray || c.cmdXray != nil)
			success = c.running
			c.mu.Unlock()
			if success {
				return nil
			}
			return fmt.Errorf("内核已退出，请检查日志")
		}
		time.Sleep(80 * time.Millisecond)
	}
	return fmt.Errorf("等待内核端口就绪超时，请检查日志")
}

func (c *CoreManager) Stop() {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.stopLocked()
}

// stopLocked 必须持有 opMu；先清状态再终止进程，退出回调不会误伤下一次启动。
func (c *CoreManager) stopLocked() {
	c.mu.Lock()
	processes := []*coreProcess{c.cmdMihomo, c.cmdXray}
	c.running = false
	c.cmdMihomo = nil
	c.cmdXray = nil
	c.mu.Unlock()
	for _, p := range processes {
		if p != nil {
			_ = p.cmd.Process.Kill()
		}
	}
	for _, p := range processes {
		if p == nil {
			continue
		}
		select {
		case <-p.done:
		case <-time.After(3 * time.Second):
			c.appendLog("[应用] 等待内核退出超时")
		}
	}
}

// TestNode 通过指定本地端口发起一次 HTTP 请求测试节点连通性，返回延迟毫秒数
func TestNode(port int) (int, error) {
	proxyURL := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	defer transport.CloseIdleConnections() // 每次测试只使用一次连接，及时释放空闲连接与协程。
	client := &http.Client{
		Transport: transport,
		Timeout:   8 * time.Second,
	}
	start := time.Now()
	resp, err := client.Get("http://www.gstatic.com/generate_204")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return 0, fmt.Errorf("连通性检查返回 HTTP %d", resp.StatusCode)
	}
	return int(time.Since(start).Milliseconds()), nil
}
