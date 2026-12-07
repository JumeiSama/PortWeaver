package main

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// localOnly 限制 Host 与跨站写入。UI 是本机控制台，外部网站不能借浏览器
// 修改节点或启动代理；不放开 CORS，原生 WebView 和浏览器使用相同策略。
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || host != "127.0.0.1" {
			http.Error(w, "Invalid host", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Scheme != "http" || u.Host != r.Host {
				http.Error(w, "Invalid origin", http.StatusForbidden)
				return
			}
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Cross-site request denied", http.StatusForbidden)
			return
		}
		readOnly := map[string]bool{"/api/ping": true, "/api/state": true, "/api/logs": true, "/api/preferences": true}
		if strings.HasPrefix(r.URL.Path, "/api/") && !readOnly[r.URL.Path] && r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
