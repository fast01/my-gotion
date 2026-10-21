package domain

import (
	"fmt"
	"net/url"
	"strings"
)

const (
	// ProviderWebDAV is the generic RFC 4918 folder backend.
	ProviderWebDAV = "webdav"
	// ProviderGitHub stores the workspace in a GitHub repository through the
	// REST Contents and Git Data APIs.
	ProviderGitHub = "github"
)

// SyncConfig defines the remote backend, its credentials and what to sync.
// The provider defaults to WebDAV when the field is absent, so configurations
// written before providers existed keep working unchanged.
type SyncConfig struct {
	Provider   string `json:"provider,omitempty"`
	URL        string `json:"url"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	RemotePath string `json:"remotePath"`
	Enabled    bool   `json:"enabled"`

	GitHubToken  string `json:"githubToken,omitempty"`
	GitHubOwner  string `json:"githubOwner,omitempty"`
	GitHubRepo   string `json:"githubRepo,omitempty"`
	GitHubBranch string `json:"githubBranch,omitempty"`
	// GitHubAPIURL defaults to https://api.github.com. Set it for GitHub
	// Enterprise (https://host/api/v3) or a test server.
	GitHubAPIURL string `json:"githubApiUrl,omitempty"`
}

// ProviderKind normalizes the provider name; an empty value is WebDAV.
func (c SyncConfig) ProviderKind() string {
	switch p := strings.ToLower(strings.TrimSpace(c.Provider)); p {
	case "":
		return ProviderWebDAV
	default:
		return p
	}
}

// Configured reports whether the chosen backend has the minimum settings a
// sync attempt needs. It gates the background loop and the debounced sync.
func (c SyncConfig) Configured() bool {
	if c.ProviderKind() == ProviderGitHub {
		return strings.TrimSpace(c.GitHubOwner) != "" &&
			strings.TrimSpace(c.GitHubRepo) != "" &&
			strings.TrimSpace(c.GitHubToken) != ""
	}
	return strings.TrimSpace(c.URL) != ""
}

// GitHubBranchName returns the configured branch, defaulting to main.
func (c SyncConfig) GitHubBranchName() string {
	if b := strings.TrimSpace(c.GitHubBranch); b != "" {
		return b
	}
	return "main"
}

// ValidateConfig checks the settings the selected backend needs before any
// request is attempted, so the status badge explains the mistake instead of a
// transport error.
func ValidateConfig(cfg SyncConfig) error {
	switch cfg.ProviderKind() {
	case ProviderGitHub:
		if strings.TrimSpace(cfg.GitHubOwner) == "" {
			return fmt.Errorf("github owner is empty")
		}
		if strings.TrimSpace(cfg.GitHubRepo) == "" {
			return fmt.Errorf("github repository is empty")
		}
		if strings.TrimSpace(cfg.GitHubToken) == "" {
			return fmt.Errorf("github token is empty")
		}
		if api := strings.TrimSpace(cfg.GitHubAPIURL); api != "" {
			u, err := url.Parse(api)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("invalid github api url %q: expected http(s)://host/api/v3", api)
			}
		}
		return nil
	case ProviderWebDAV:
		u, err := url.Parse(cfg.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("invalid webdav url %q: expected http(s)://host/path", cfg.URL)
		}
		return nil
	default:
		return fmt.Errorf("unknown sync provider %q", cfg.Provider)
	}
}

// SyncState defines the sync engine operational status.
type SyncState string

const (
	StateSynced  SyncState = "synced"
	StateSyncing SyncState = "syncing"
	StateOffline SyncState = "offline"
	StateError   SyncState = "error"
)

// SyncStatus holds current status and last sync timestamp.
type SyncStatus struct {
	State        SyncState `json:"state"`
	Message      string    `json:"message"`
	LastSyncTime int64     `json:"lastSyncTime"`
}
