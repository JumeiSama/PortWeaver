package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// coreReadiness 用一个仅监听回环地址的 DIRECT 代理入口验证转发引擎已就绪。
// mihomo 会先开放端口，再结束初始化；仅检查 TCP 可连接会偶发过早报告成功。
// 目标服务器也在本机，因此此检查不需要联网，更不会使用用户节点的密码或流量。
type coreReadiness struct {
	reservation net.Listener
	server      *http.Server
	transport   *http.Transport
	client      *http.Client
	url         string
	port        int
}

func newCoreReadiness(st *AppState) (*coreReadiness, error) {
	reserved := map[int]bool{}
	for _, n := range st.Nodes {
		if n.Disabled || n.ParseErr != "" {
			continue
		}
		reserved[n.Port] = true
		if n.Core == "xray" {
			reserved[internalPort(n.Port)] = true
		}
	}
	// 系统临时端口可能碰到尚未启动的用户端口；保留被选中的监听器以避免自相冲突。
	listen := func() (net.Listener, error) {
		for attempt := 0; attempt < 64; attempt++ {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return nil, err
			}
			port := ln.Addr().(*net.TCPAddr).Port
			if !reserved[port] {
				reserved[port] = true
				return ln, nil
			}
			ln.Close()
		}
		return nil, fmt.Errorf("无法分配本机启动检查端口")
	}
	origin, err := listen()
	if err != nil {
		return nil, err
	}
	proxy, err := listen()
	if err != nil {
		origin.Close()
		return nil, err
	}
	proxyURL := &url.URL{Scheme: "http", Host: proxy.Addr().String()}
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true}
	server := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, "mpp-core-ready")
		}),
	}
	p := &coreReadiness{
		reservation: proxy,
		server:      server,
		transport:   transport,
		client:      &http.Client{Transport: transport, Timeout: 300 * time.Millisecond},
		url:         "http://" + origin.Addr().String() + "/",
		port:        proxy.Addr().(*net.TCPAddr).Port,
	}
	go server.Serve(origin)
	return p, nil
}

func (p *coreReadiness) ready() bool {
	response, err := p.client.Get(p.url)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 128))
	return err == nil && response.StatusCode == http.StatusOK && string(body) == "mpp-core-ready"
}

func (p *coreReadiness) close() {
	p.reservation.Close()
	p.server.Close()
	p.transport.CloseIdleConnections()
}
