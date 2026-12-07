package main

import (
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

//go:embed cores
var bundledCores embed.FS

type bundledCore struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}
type coreManifest struct {
	Target string        `json:"target"`
	Cores  []bundledCore `json:"cores"`
}

var extractMu sync.Mutex

func readCoreManifest() (coreManifest, error) {
	var m coreManifest
	b, err := bundledCores.ReadFile("cores/manifest.json")
	if err != nil {
		return m, fmt.Errorf("此构建未包含内核，请使用完整发行包，或先运行 scripts/prepare_cores.py")
	}
	if err = json.Unmarshal(b, &m); err != nil {
		return m, err
	}
	if m.Target != runtime.GOOS+"-"+runtime.GOARCH {
		return m, fmt.Errorf("内核平台 %s 与当前应用不匹配", m.Target)
	}
	return m, nil
}

// resolveBundledCore 仅从编译时嵌入的资源取内核，不依赖 PATH、v2rayN 或网络。
// 版本隔离避免升级覆盖正在运行的内核；每次启动校验摘要，缓存损坏时自动修复。
func resolveBundledCore(name string) (string, error) {
	extractMu.Lock()
	defer extractMu.Unlock()
	m, err := readCoreManifest()
	if err != nil {
		return "", err
	}
	for _, item := range m.Cores {
		if item.Name != name {
			continue
		}
		exe := name
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		dir := filepath.Join(appDataDir(), "cores", m.Target, item.Version)
		path := filepath.Join(dir, exe)
		if data, err := os.ReadFile(path); err == nil && digest(data) == item.SHA256 {
			if err = os.Chmod(path, 0o700); err != nil {
				return "", err
			}
			return path, nil
		}
		compressed, err := bundledCores.Open("cores/" + name + ".gz")
		if err != nil {
			return "", err
		}
		defer compressed.Close()
		reader, err := gzip.NewReader(compressed)
		if err != nil {
			return "", err
		}
		defer reader.Close()
		data, err := io.ReadAll(io.LimitReader(reader, 256<<20))
		if err != nil {
			return "", err
		}
		if digest(data) != item.SHA256 {
			return "", fmt.Errorf("%s 内核校验失败，请重新下载发行包", name)
		}
		if err = writePrivateFile(path, data); err != nil {
			return "", err
		}
		if err = os.Chmod(path, 0o700); err != nil {
			return "", err
		}
		return path, nil
	}
	return "", fmt.Errorf("未包含 %s 内核", name)
}

func digest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

// bundledCoreStatus 只读取嵌入的清单，刷新页面不触发解压或文件写入。
func bundledCoreStatus() map[string]any {
	m, err := readCoreManifest()
	if err != nil {
		return map[string]any{"ready": false, "error": err.Error(), "target": runtime.GOOS + "-" + runtime.GOARCH}
	}
	return map[string]any{"ready": true, "target": m.Target, "items": m.Cores}
}
