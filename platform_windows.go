package main

import "runtime"

func platformInfo() map[string]any {
	return map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH, "nativeWindow": false}
}
func activateExisting(port int) bool {
	showOrOpenAppWindow("http://127.0.0.1:" + itoa(port))
	return true
}
