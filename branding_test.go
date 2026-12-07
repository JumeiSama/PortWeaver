package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// 迁移涉及节点凭据：用临时文件验证旧配置不被改写，新版配置始终优先。
func TestRebrandedStateMigration(t *testing.T) {
	dir := t.TempDir()
	legacyFile := filepath.Join(dir, "original", "state.json")
	file := filepath.Join(dir, "rebranded", "state.json")
	legacy := []byte(`{"settings":{"basePort":21500},"autoStart":true,"language":"en","nodes":[{"id":"legacy-node","name":"Existing node","link":"trojan://password@example.com:443#Example","port":21500}]}`)
	if err := writePrivateFile(legacyFile, legacy); err != nil {
		t.Fatal(err)
	}
	st := loadStateAt(file, legacyFile)
	if len(st.Nodes) != 1 || st.Nodes[0].ID != "legacy-node" || st.Nodes[0].Port != 21500 || st.Language != "en" {
		t.Fatalf("legacy nodes and preferences were not preserved: %+v", st)
	}
	if st.AutoStart {
		t.Fatal("migration must not automatically contend with the original app's ports")
	}
	if data, err := os.ReadFile(legacyFile); err != nil || !bytes.Equal(data, legacy) {
		t.Fatal("migration modified the original configuration")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("separate branded state was not saved: %v", err)
	}
	st.Nodes[0].Name = "New name"
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	if again := loadStateAt(file, legacyFile); again.Nodes[0].Name != "New name" {
		t.Fatal("existing branded configuration was replaced by the legacy one")
	}
	// 已存在的损坏文件仍留给用户恢复；不能静默用旧节点替换它。
	if err := os.WriteFile(file, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if bad := loadStateAt(file, legacyFile); len(bad.Nodes) != 0 {
		t.Fatal("corrupt branded state must not cause an implicit legacy import")
	}
}
