package sync

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"my-gotion/internal/domain"
)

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

// Load reads the sync configuration from disk. Returns default if not exists.
func (s *ConfigStore) Load() (domain.SyncConfig, error) {
	data, err := os.ReadFile(s.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return domain.SyncConfig{RemotePath: "/mygotion"}, nil
		}
		return domain.SyncConfig{}, fmt.Errorf("failed to read sync config: %w", err)
	}
	var cfg domain.SyncConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return domain.SyncConfig{}, fmt.Errorf("failed to parse sync config: %w", err)
	}
	return cfg, nil
}

// Save writes the sync configuration to disk with 0600 permissions.
func (s *ConfigStore) Save(cfg domain.SyncConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal sync config: %w", err)
	}
	return os.WriteFile(s.configPath, data, 0600)
}
