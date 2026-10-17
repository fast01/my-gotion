package sync

import (
	"os"
	"testing"
)

func TestSyncConfigAndEngine(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "sync-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	cfgStore := NewConfigStore(tmpDir)
	cfg, err := cfgStore.Load()
	if err != nil {
		t.Fatalf("Load config failed: %v", err)
	}
	if cfg.Enabled {
		t.Errorf("expected default enabled to be false")
	}

	cfg.URL = "http://127.0.0.1:9999/webdav"
	cfg.Username = "user"
	cfg.Password = "pass"
	cfg.Enabled = true
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("Save config failed: %v", err)
	}

	reloaded, err := cfgStore.Load()
	if err != nil {
		t.Fatalf("Reload config failed: %v", err)
	}
	if reloaded.URL != cfg.URL || !reloaded.Enabled {
		t.Errorf("reloaded config mismatch: %+v", reloaded)
	}

	engine := NewSyncEngine(tmpDir, cfgStore)
	status := engine.GetStatus()
	if status.State != StateSynced {
		t.Errorf("expected initial state StateSynced, got %s", status.State)
	}

	// Test connection with unreachable server (should return error cleanly without panic)
	_, err = engine.TestConnection(cfg)
	if err == nil {
		t.Errorf("expected connection error for dummy url, got nil")
	}
}
