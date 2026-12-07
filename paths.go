package main

import (
	"os"
	"path/filepath"
	"runtime"
)

// appDataDir 将可写数据与程序分离：macOS 应用可能位于只读磁盘映像或
// App Translocation 目录，不能把节点凭据写回 .app。环境变量也方便隔离测试。
func appDataDir() string {
	if dir := os.Getenv("MPP_DATA_DIR"); dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			return abs
		}
	}
	if runtime.GOOS == "windows" {
		return exeDir()
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "PortWeaver")
	}
	return filepath.Join(exeDir(), "data")
}

// writePrivateFile 在同一目录原子替换文件，避免写到一半退出损坏配置；
// 0600 权限使节点链接与密码仅对当前用户可读。
func writePrivateFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".mpp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
