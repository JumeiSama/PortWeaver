//go:build !windows && (!darwin || !cgo)

package main

import (
	"os"
	"os/exec"
	"runtime"
)

func nativeWindowAvailable() bool { return false }
func openBrowser(_ []string, url string, _ ...string) {
	if os.Getenv("MPP_NO_UI") == "1" {
		return
	}
	launcher := "xdg-open"
	if runtime.GOOS == "darwin" {
		launcher = "open"
	}
	cmd := exec.Command(launcher, url)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}
func runTray(_ string, _ *AppState) { select {} }
