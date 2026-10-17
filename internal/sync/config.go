package sync

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// SyncConfig defines the WebDAV server credentials and configuration.
type SyncConfig struct {
	URL        string `json:"url"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	RemotePath string `json:"remotePath"`
	Enabled    bool   `json:"enabled"`
}

// ConfigStore handles reading and writing data/sync_config.json.
type ConfigStore struct {
	configPath string
}

// NewConfigStore creates a new ConfigStore instance.
func NewConfigStore(baseDir string) *ConfigStore {
	return &ConfigStore{
		configPath: filepath.Join(baseDir, "sync_config.json"),
	}
}

// Load reads the SyncConfig from disk. Returns default if not exists.
func (s *ConfigStore) Load() (SyncConfig, error) {
	data, err := os.ReadFile(s.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return SyncConfig{RemotePath: "/mygotion"}, nil
		}
		return SyncConfig{}, fmt.Errorf("failed to read sync config: %w", err)
	}
	var cfg SyncConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return SyncConfig{}, fmt.Errorf("failed to parse sync config: %w", err)
	}
	return cfg, nil
}

// Save writes the SyncConfig to disk with 0600 permissions.
func (s *ConfigStore) Save(cfg SyncConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal sync config: %w", err)
	}
	return os.WriteFile(s.configPath, data, 0600)
}
