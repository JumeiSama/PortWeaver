package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

// 限制整个应用的同时测速数，节点很多或连续点击时也不会耗尽连接与文件句柄。
var latencySlots = make(chan struct{}, 8)

// jsonResp 向客户端写出 JSON 响应
func jsonResp(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// jsonErr 写出统一格式的错误响应
func jsonErr(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// registerAPI 注册所有 REST 接口路由
func registerAPI(mux *http.ServeMux, st *AppState) {
	mux.HandleFunc("/api/activate", func(w http.ResponseWriter, r *http.Request) {
		showOrOpenAppWindow("http://" + r.Host)
		w.WriteHeader(http.StatusNoContent)
	})
	// 应用标识接口，用于单实例检测
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		jsonResp(w, map[string]string{"app": "PortWeaver"})
	})

	// 界面窗口关闭信标：网页在 pagehide 时通过 sendBeacon 通知，
	// 由托盘逻辑在首次关闭时弹出"已最小化到托盘"气泡提示
	mux.HandleFunc("/api/ui-closed", func(w http.ResponseWriter, r *http.Request) {
		trayOnUIClose()
		w.WriteHeader(http.StatusNoContent)
	})

	// 关闭确认窗口的选择回调：action 为 "exit"/"tray"，remember 表示是否记住该选择。
	// 由独立的网页关闭确认窗口（close.html）提交，交托盘线程执行实际动作。
	mux.HandleFunc("/api/close-choice", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action   string `json:"action"`
			Remember bool   `json:"remember"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		trayOnCloseChoice(req.Action, req.Remember)
		w.WriteHeader(http.StatusNoContent)
	})

	// 获取完整状态：设置、节点列表、运行状态
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		resp := map[string]any{
			"configurationRevision": configurationRevision(st),
			"subscriptions":         st.Subscriptions,
			"settings":              st.Settings,
			"nodes":                 st.Nodes,
			"running":               core.IsRunning(),
			"language":              normalizeLanguage(st.Language),
			"cores":                 bundledCoreStatus(),
			"platform":              platformInfo(),
		}
		buf, _ := json.Marshal(resp)
		st.mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(buf)
	})

	mux.HandleFunc("/api/language", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Language string `json:"language"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		st.SetLanguage(req.Language)
		jsonResp(w, map[string]string{"language": st.GetLanguage()})
	})

	// 界面偏好：关闭按钮(X)行为 / 界面浏览器 / 界面语言。
	// GET 返回当前取值与可选浏览器列表（供网页下拉框渲染）；POST 即时保存提交的字段。
	mux.HandleFunc("/api/preferences", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// 用指针区分"未提交"与"提交了空串"，只更新明确提交的字段
			var req struct {
				CloseAction   *string `json:"closeAction"`
				BrowserChoice *string `json:"browserChoice"`
				Language      *string `json:"language"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				jsonErr(w, "请求格式错误")
				return
			}
			if req.CloseAction != nil {
				st.SetCloseAction(*req.CloseAction)
			}
			if req.BrowserChoice != nil {
				st.SetBrowserChoice(*req.BrowserChoice)
			}
			if req.Language != nil {
				st.SetLanguage(*req.Language)
			}
			jsonResp(w, map[string]bool{"ok": true})
			return
		}
		// GET：组装可选浏览器列表（仅支持独立应用窗口的浏览器）与系统默认浏览器名
		installed := detectInstalledBrowsers()
		browsers := []map[string]string{}
		for _, b := range appModeBrowsers(installed) {
			browsers = append(browsers, map[string]string{"id": b.ID, "name": b.Name})
		}
		systemName := ""
		if sys, ok := systemDefaultAppModeBrowser(installed); ok {
			systemName = sys.Name
		}
		jsonResp(w, map[string]any{
			"closeAction":       st.GetCloseAction(),
			"browserChoice":     st.GetBrowserChoice(),
			"language":          st.GetLanguage(),
			"browsers":          browsers,
			"systemBrowserName": systemName,
		})
	})

	registerSubscriptionAPI(mux, st)

	// 批量导入分享链接，逐行解析，返回成功/失败统计
	mux.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Links string `json:"links"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		st.mu.Lock()
		existing := map[string]bool{}
		for _, n := range st.Nodes {
			if n.SubscriptionID == "" {
				existing[n.Link] = true
			}
		}
		added, skipped := 0, 0
		var failed []string
		for _, line := range strings.Split(req.Links, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if existing[line] {
				skipped++ // 跳过完全相同的重复链接
				continue
			}
			node, err := ParseLink(line)
			if err != nil {
				failed = append(failed, err.Error())
				continue
			}
			existing[line] = true
			st.Nodes = append(st.Nodes, node)
			added++
		}
		saveErr := st.saveLocked()
		st.mu.Unlock()
		if saveErr != nil {
			jsonErr(w, "保存配置失败: "+saveErr.Error())
			return
		}
		jsonResp(w, map[string]any{"added": added, "skipped": skipped, "failed": failed})
	})

	// 更新单个节点的名称或端口
	mux.HandleFunc("/api/update", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Port int    `json:"port"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		if req.Port < 0 || req.Port > 55535 {
			jsonErr(w, "端口必须在 0-55535 之间")
			return
		}
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, n := range st.Nodes {
			if n.ID == req.ID {
				if req.Name != "" {
					n.Name = req.Name
				}
				if req.Port >= 0 {
					n.Port = req.Port
				}
				if err := st.saveLocked(); err != nil {
					jsonErr(w, "保存配置失败: "+err.Error())
					return
				}
				jsonResp(w, map[string]bool{"ok": true})
				return
			}
		}
		jsonErr(w, "节点不存在")
	})

	// 删除选中的节点
	mux.HandleFunc("/api/delete", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		del := map[string]bool{}
		for _, id := range req.IDs {
			del[id] = true
		}
		st.mu.Lock()
		var kept []*Node
		for _, n := range st.Nodes {
			if !del[n.ID] {
				kept = append(kept, n)
			}
		}
		removed := len(st.Nodes) - len(kept)
		st.Nodes = kept
		saveErr := st.saveLocked()
		st.mu.Unlock()
		if saveErr != nil {
			jsonErr(w, "保存配置失败: "+saveErr.Error())
			return
		}
		jsonResp(w, map[string]int{"removed": removed})
	})

	// 自动为未分配端口的节点分配端口
	mux.HandleFunc("/api/assign", func(w http.ResponseWriter, r *http.Request) {
		count, err := st.AutoAssignPorts()
		if err != nil {
			jsonErr(w, err.Error())
			return
		}
		jsonResp(w, map[string]int{"assigned": count})
	})

	// 启动代理服务（已运行时相当于重启，应用最新配置）
	mux.HandleFunc("/api/start", func(w http.ResponseWriter, r *http.Request) {
		// 启动前自动补齐未分配的端口，省去手动点"自动分配"
		if _, err := st.AutoAssignPorts(); err != nil {
			jsonErr(w, err.Error())
			return
		}
		if err := core.Start(st); err != nil {
			jsonErr(w, err.Error())
			return
		}
		// 记录运行状态，应用下次启动时自动恢复服务
		st.mu.Lock()
		st.AutoStart = true
		saveErr := st.saveLocked()
		st.mu.Unlock()
		if saveErr != nil {
			jsonErr(w, "保存配置失败: "+saveErr.Error())
			return
		}
		jsonResp(w, map[string]bool{"ok": true})
	})

	// 停止代理服务
	mux.HandleFunc("/api/stop", func(w http.ResponseWriter, r *http.Request) {
		core.Stop()
		st.mu.Lock()
		st.AutoStart = false
		saveErr := st.saveLocked()
		st.mu.Unlock()
		if saveErr != nil {
			jsonErr(w, "保存配置失败: "+saveErr.Error())
			return
		}
		jsonResp(w, map[string]bool{"ok": true})
	})

	// 并发测试所有节点的连通性和延迟
	mux.HandleFunc("/api/test", func(w http.ResponseWriter, r *http.Request) {
		if !core.IsRunning() {
			jsonErr(w, "请先启动服务")
			return
		}
		st.mu.Lock()
		// 保存值快照，测速期间编辑或删除节点不会与 goroutine 共享可变节点指针。
		nodes := make([]Node, 0, len(st.Nodes))
		for _, node := range st.Nodes {
			nodes = append(nodes, *node)
		}
		st.mu.Unlock()
		var wg sync.WaitGroup
		for _, n := range nodes {
			if n.Disabled || n.Port <= 0 || n.ParseErr != "" {
				continue
			}
			select {
			case latencySlots <- struct{}{}:
			case <-r.Context().Done():
				wg.Wait()
				return
			}
			wg.Add(1)
			go func(n Node) {
				defer wg.Done()
				defer func() { <-latencySlots }()
				ms, err := TestNode(n.Port)
				st.mu.Lock()
				for _, current := range st.Nodes {
					// 只更新仍存在且端口没有变化的节点，避免旧结果覆盖新配置。
					if current.ID == n.ID && current.Port == n.Port {
						current.DelayMs = ms
						if err != nil {
							current.DelayMs = -1
						}
						break
					}
				}
				st.mu.Unlock()
			}(n)
		}
		wg.Wait()
		jsonResp(w, map[string]bool{"ok": true})
	})

	// 获取内核运行日志
	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		jsonResp(w, map[string]any{"logs": core.Logs()})
	})

	// 保存应用设置
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		var req Settings
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		if req.BasePort <= 0 || req.BasePort > 55535 {
			jsonErr(w, "起始端口必须在 1-55535 之间")
			return
		}
		// 手工路径不再参与运行，避免旧配置覆盖内置内核。
		req.CorePath = ""
		req.XrayPath = ""
		st.mu.Lock()
		st.Settings = req
		saveErr := st.saveLocked()
		st.mu.Unlock()
		if saveErr != nil {
			jsonErr(w, "保存配置失败: "+saveErr.Error())
			return
		}
		jsonResp(w, map[string]bool{"ok": true})
	})
}
