//go:build !windows

package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

const browserSystem = "system"

type browserInfo struct {
	ID, Name string
	AppMode  bool
}

var mainWindowTitles = []string{"PortWeaver · 多端口代理", "PortWeaver"}

func normalizeBrowserChoice(string) string                          { return browserSystem }
func detectInstalledBrowsers() []browserInfo                        { return nil }
func appModeBrowsers(b []browserInfo) []browserInfo                 { return b }
func systemDefaultAppModeBrowser([]browserInfo) (browserInfo, bool) { return browserInfo{}, false }
func setProcessAppUserModelID()                                     {}
func hideWindow(*exec.Cmd)                                          {}
func showAppWindow() bool                                           { return false }
func showOrOpenAppWindow(url string)                                { openBrowser(mainWindowTitles, url) }
func trayOnUIClose()                                                {} // 原生窗口由 AppKit 管理；页面刷新不能触发退出。
func trayOnCloseChoice(action string, remember bool) {
	if action == "exit" {
		core.Stop()
		os.Exit(0)
	}
}

// acquireSingleInstance 使用内核文件锁，崩溃后锁自动释放，不留下“假在线”状态。
// 锁文件放在用户目录，不要求 .app 或 /Applications 可写。
func acquireSingleInstance() (func(), bool) {
	if err := os.MkdirAll(appDataDir(), 0o700); err != nil {
		return func() {}, false
	}
	f, err := os.OpenFile(filepath.Join(appDataDir(), "app.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, false
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return func() {}, true
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, false
}

func platformInfo() map[string]any {
	return map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH, "nativeWindow": nativeWindowAvailable()}
}

// 激活接口只接受同源 POST，由第二个实例调用，macOS 可唤回已隐藏的原生窗口。
func activateExisting(port int) bool {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Post("http://127.0.0.1:"+itoa(port)+"/api/activate", "application/json", nil)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}
