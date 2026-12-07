//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework Cocoa -framework WebKit -mmacosx-version-min=13.0
#include <stdlib.h>
void mpp_run(const char *url);
void mpp_open(const char *url);
*/
import "C"
import (
	"os"
	"runtime"
	"unsafe"
)

// AppKit 必须从程序的主 OS 线程启动。init 锁定后，HTTP 和内核继续由 Go 协程处理。
func init()                       { runtime.LockOSThread() }
func nativeWindowAvailable() bool { return true }
func openBrowser(_ []string, url string, _ ...string) {
	if os.Getenv("MPP_NO_UI") == "1" {
		return
	}
	s := C.CString(url)
	defer C.free(unsafe.Pointer(s))
	C.mpp_open(s)
}
func runTray(url string, _ *AppState) {
	if os.Getenv("MPP_NO_UI") == "1" {
		select {}
	}
	s := C.CString(url)
	defer C.free(unsafe.Pointer(s))
	C.mpp_run(s)
	core.Stop()
}

//export mppCloseAction
func mppCloseAction() C.int {
	switch browserState.GetCloseAction() {
	case "exit":
		return 1
	case "tray":
		return 2
	default:
		return 0
	}
}

//export mppQuit
func mppQuit() { core.Stop(); browserState.SetAutoStart(false) }
