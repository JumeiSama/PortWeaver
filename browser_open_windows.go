package main

import (
	"os/exec"
	"time"
)

// openBrowser 默认用 Chromium 应用模式打开（独立窗口、无地址栏，更像桌面应用）；
// 用户在托盘设置中选择系统默认浏览器时，会先解析 Windows 默认浏览器，再尽量用独立窗口打开。
// 不指定 --user-data-dir：沿用用户默认浏览器配置，避免新配置目录触发"同步浏览数据"等首启登录提示；
// "完全退出"时由 closeAppWindows 按窗口标题精确关闭本应用窗口（见 tray_windows.go）。
// openBrowser 打开指定界面窗口（titles 为该窗口的标题集合，用于"已打开则聚焦"判断；
// extra 为追加给浏览器的参数，仅应用模式生效，例如设置窗口用 --window-size 控制尺寸）。
func openBrowser(titles []string, url string, extra ...string) {
	browserOpenMu.Lock()
	defer browserOpenMu.Unlock()

	if focusAppWindow(titles) {
		applyTaskbarIdentityWhenReady(titles)
		return
	}
	key := titles[0]
	if time.Since(lastBrowserOpenAt[key]) < 2*time.Second {
		return
	}
	lastBrowserOpenAt[key] = time.Now()

	choice := browserSystem
	if browserState != nil {
		choice = browserState.GetBrowserChoice()
	}
	if browser, ok := findInstalledBrowser(choice); ok {
		cmd := exec.Command(browser.Path, browserArgs(browser, url, extra...)...)
		if cmd.Start() == nil {
			if browser.AppMode {
				activeAppBrowserExe = browser.ExeName
				applyTaskbarIdentityWhenReady(titles)
			}
			return
		}
	}
	_ = exec.Command("cmd", "/c", "start", "", url).Start()
	applyTaskbarIdentityWhenReady(titles)
}
