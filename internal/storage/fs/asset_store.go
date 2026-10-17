package fs

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AssetStore manages content-addressed file storage in data/assets/.
type AssetStore struct {
	assetsDir string
}

// NewAssetStore initializes the AssetStore directory.
func NewAssetStore(baseDir string) (*AssetStore, error) {
	assetsDir := filepath.Join(baseDir, "assets")
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create assets dir: %w", err)
	}
	return &AssetStore{assetsDir: assetsDir}, nil
}

// SaveAsset writes content to data/assets/<sha256>.<ext> atomically.
func (s *AssetStore) SaveAsset(filename string, content []byte) (string, error) {
	if len(content) == 0 {
		return "", fmt.Errorf("asset content cannot be empty")
	}

	hash := fmt.Sprintf("%x", sha256.Sum256(content))
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		ext = ".bin"
	}
	// Sanitize extension: keep only alphanumeric characters and leading dot
	cleanExt := "." + strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, strings.TrimPrefix(ext, "."))

	hashName := hash + cleanExt
	finalPath := filepath.Join(s.assetsDir, hashName)

	// If file already exists, return immediately (content-addressed idempotency)
	if _, err := os.Stat(finalPath); err == nil {
		return hashName, nil
	}

	tmpFile, err := os.CreateTemp(s.assetsDir, "asset-*.tmp")
	if err != nil {
		return "", fmt.Errorf("failed to create temp asset file: %w", err)
	}
	tmpName := tmpFile.Name()

	if _, err := tmpFile.Write(content); err != nil {
		tmpFile.Close()
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("failed to write asset data: %w", err)
	}

	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("failed to sync asset file: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("failed to close temp asset: %w", err)
	}

	if err := os.Rename(tmpName, finalPath); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("failed to commit asset file: %w", err)
	}

	return hashName, nil
}

// GetAssetPath returns the absolute path of a stored asset.
func (s *AssetStore) GetAssetPath(hashName string) (string, error) {
	cleanName := filepath.Base(hashName)
	if cleanName != hashName || strings.Contains(hashName, "..") {
		return "", fmt.Errorf("invalid asset filename: %s", hashName)
	}
	path := filepath.Join(s.assetsDir, cleanName)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("asset not found: %s", hashName)
	}
	return path, nil
}

// AssetsDir returns the underlying directory.
func (s *AssetStore) AssetsDir() string {
	return s.assetsDir
}
