package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSendConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "send.json")
	data := []byte(`{
  "targets": [
    {"name":"t1","protocol":"udp","host":"127.0.0.1","port":9000,"payload_size":8,"workers":1}
  ]
}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	cfg, err := LoadSendConfig(path)
	if err != nil {
		t.Fatalf("LoadSendConfig error: %v", err)
	}
	if cfg.LogIntervalSeconds != 2 {
		t.Fatalf("expected default log interval")
	}
	if cfg.Magic != "ERS1" {
		t.Fatalf("expected default magic")
	}
}

func TestLoadRecvConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recv.json")
	data := []byte(`{
  "listeners": [
    {"name":"l1","protocol":"udp","bind_ip":"127.0.0.1","port":9001}
  ]
}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	cfg, err := LoadRecvConfig(path)
	if err != nil {
		t.Fatalf("LoadRecvConfig error: %v", err)
	}
	if cfg.LogIntervalSeconds != 2 {
		t.Fatalf("expected default log interval")
	}
	if cfg.Magic != "ERS1" {
		t.Fatalf("expected default magic")
	}
}

func TestLoadSendConfigNoTargets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "send.json")
	data := []byte(`{"targets":[]}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := LoadSendConfig(path); err == nil {
		t.Fatalf("expected error for empty targets")
	}
}

func TestLoadRecvConfigNoListeners(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recv.json")
	data := []byte(`{"listeners":[]}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := LoadRecvConfig(path); err == nil {
		t.Fatalf("expected error for empty listeners")
	}
}
