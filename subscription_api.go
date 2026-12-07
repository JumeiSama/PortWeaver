package main

import (
	"encoding/json"
	"net/http"
)

// 订阅沿用本机 API 的 POST 与来源校验；下载地址不写入日志，状态页只在本机可访问。
func registerSubscriptionAPI(mux *http.ServeMux, st *AppState) {
	mux.HandleFunc("/api/subscriptions/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		sub, count, err := st.updateSubscription(r.Context(), "", req.Name, req.URL)
		if err != nil {
			jsonErr(w, err.Error())
			return
		}
		jsonResp(w, map[string]any{"subscription": sub, "count": count})
	})
	mux.HandleFunc("/api/subscriptions/refresh", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"id"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.ID == "" {
			jsonErr(w, "缺少订阅 ID")
			return
		}
		sub, count, err := st.updateSubscription(r.Context(), req.ID, "", "")
		if err != nil {
			jsonErr(w, err.Error())
			return
		}
		jsonResp(w, map[string]any{"subscription": sub, "count": count})
	})
	mux.HandleFunc("/api/subscriptions/delete", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"id"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.ID == "" {
			jsonErr(w, "缺少订阅 ID")
			return
		}
		if err := st.deleteSubscription(req.ID); err != nil {
			jsonErr(w, err.Error())
			return
		}
		jsonResp(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/nodes/enabled", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs     []string `json:"ids"`
			Enabled bool     `json:"enabled"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			jsonErr(w, "请求格式错误")
			return
		}
		count, err := st.setNodesEnabled(req.IDs, req.Enabled)
		if err != nil {
			jsonErr(w, err.Error())
			return
		}
		jsonResp(w, map[string]int{"updated": count})
	})
}
