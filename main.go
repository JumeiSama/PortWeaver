package main

import (
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

// uiPort 是网页界面的固定端口；被占用时会向后顺延
const uiPort = 23456

var (
	browserOpenMu sync.Mutex
	// lastBrowserOpenAt 按窗口类型（主界面/设置）分别记录上次打开时间，做防抖去重；
	// 分键是为了"刚开主界面又马上开设置窗口"时两者互不影响。
	lastBrowserOpenAt   = map[string]time.Time{}
	browserState        *AppState
	activeAppBrowserExe string
)

// main 程序入口：加载状态 → 启动本地 HTTP 服务 → 打开浏览器窗口
func main() {
	setProcessAppUserModelID()

	st := LoadState()
	browserState = st

	if release, alreadyRunning := acquireSingleInstance(); alreadyRunning {
		for i := 0; i < 20; i++ {
			if openExistingInstance() {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		return
	} else {
		defer release()
	}

	// 直接保留已绑定的监听器，消除“检查空闲后重新绑定”的端口竞争窗口。
	var listener net.Listener
	port := uiPort
	for i := 0; i < 10; i++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			listener = ln
			break
		}
		if isSelfRunning(port) {
			activateExisting(port)
			return
		}
		port++
	}
	if listener == nil {
		fmt.Fprintln(os.Stderr, "界面端口 23456-23465 均被占用")
		return
	}
	defer listener.Close()

	mux := http.NewServeMux()
	registerAPI(mux, st)
	// 静态页面：embed 的 web 目录作为站点根目录
	webRoot, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(webRoot)))

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := "http://" + addr

	// 接收退出信号时先停掉内核进程，避免 mihomo 残留
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		core.Stop()
		os.Exit(0)
	}()

	// 延迟打开浏览器，等服务先就绪
	go func() {
		time.Sleep(300 * time.Millisecond)
		openBrowser(mainWindowTitles, url)
	}()

	// 上次退出时服务在运行，则自动恢复代理服务
	if st.AutoStart {
		go func() {
			if err := core.Start(st); err != nil {
				core.appendLog("[应用] 自动恢复服务失败: " + err.Error())
			}
		}()
	}

	fmt.Println("PortWeaver · 多端口代理已启动:", url)
	// HTTP 服务放到后台 goroutine，主线程留给系统托盘的消息循环
	go func() {
		if err := http.Serve(listener, localOnly(mux)); err != nil {
			fmt.Println("服务启动失败:", err)
			os.Exit(1)
		}
	}()

	// 进入系统托盘消息循环（阻塞）。关闭界面窗口后按设置决定退出/最小化到托盘，
	// 仅当真正退出时才结束进程。
	runTray(url, st)
}

// openExistingInstance 尝试唤起已经运行的实例；用于第二次双击 exe 时不再新建后端。
func openExistingInstance() bool {
	for i := 0; i < 10; i++ {
		port := uiPort + i
		if isSelfRunning(port) {
			activateExisting(port)
			return true
		}
	}
	return showAppWindow()
}

// isSelfRunning 检查指定端口上是否已经运行着本应用（通过 /api/ping 的标识判断）
func isSelfRunning(port int) bool {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	buf := make([]byte, 64)
	n, _ := resp.Body.Read(buf)
	return resp.StatusCode == 200 && string(buf[:n]) != "" &&
		string(buf[:n]) != "{}" && containsStr(string(buf[:n]), "PortWeaver")
}

// containsStr 简单的子串判断辅助函数
func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func itoa(n int) string { return strconv.Itoa(n) }
