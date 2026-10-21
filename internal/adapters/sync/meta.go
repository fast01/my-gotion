package sync

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"my-gotion/internal/domain"
)

// metaFileName is the sync state file, stored next to sync_config.json. It lives
// outside pages/, databases/ and assets/, so it is never synced itself.
const metaFileName = "sync_meta.json"

// lastSyncPersistEvery bounds how often an otherwise unchanged state file is
// rewritten just to advance lastSyncTime.
const lastSyncPersistEvery = 5 * time.Minute

// FileMeta is the last state of one file that local disk and the server agreed
// on. It is the common ancestor of the three-way comparison in syncFolder: a
// side has "changed" when it no longer matches this record.
type FileMeta struct {
	Hash          string `json:"hash"`                 // sha256 of the content both sides held
	ModTime       int64  `json:"modTime"`              // local mtime, unix ms
	Size          int64  `json:"size"`                 // local size in bytes
	RemoteETag    string `json:"remoteETag,omitempty"` // server ETag; empty when the server sends none
	RemoteModTime int64  `json:"remoteModTime"`        // server Last-Modified, unix ms
	RemoteSize    int64  `json:"remoteSize"`           // server Content-Length
}

// remoteMatches reports whether the server's file is still the one recorded.
// ETags are authoritative; servers that send none fall back to size + mtime.
func (m FileMeta) remoteMatches(ri remoteInfo) bool {
	if m.RemoteETag != "" && ri.ETag != "" {
		return m.RemoteETag == ri.ETag
	}
	return m.RemoteSize == ri.Size && m.RemoteModTime == ri.ModTime
}

func (m *FileMeta) setRemote(ri remoteInfo) {
	m.RemoteETag, m.RemoteModTime, m.RemoteSize = ri.ETag, ri.ModTime, ri.Size
}

// syncMeta is the persisted content of sync_meta.json. Loading it on startup
// is what keeps conflict detection correct across restarts.
type syncMeta struct {
	Remote       string              `json:"remote"`       // remote location the entries describe
	LastSyncTime int64               `json:"lastSyncTime"` // unix ms of the last fully successful sync
	Files        map[string]FileMeta `json:"files"`        // slash path relative to the workspace root, e.g. pages/<id>.json

	path  string
	dirty bool
}

// loadSyncMeta reads the state file. A missing or unreadable file yields an
// empty state, which only means the next sync compares file contents instead
// of trusting history: it can cost bandwidth, never data.
func loadSyncMeta(p string) *syncMeta {
	m := &syncMeta{path: p, Files: map[string]FileMeta{}}
	data, err := os.ReadFile(p)
	if err != nil {
		return m
	}
	var disk syncMeta
	if err := json.Unmarshal(data, &disk); err != nil {
		return m
	}
	m.Remote, m.LastSyncTime = disk.Remote, disk.LastSyncTime
	if disk.Files != nil {
		m.Files = disk.Files
	}
	return m
}

// bind ties the state to one remote location. Entries recorded against another
// server or folder say nothing about this one, so they are dropped and the next
// sync starts from content comparison rather than overwriting on stale history.
func (m *syncMeta) bind(remote string) {
	if m.Remote == remote {
		return
	}
	m.Remote = remote
	m.Files = map[string]FileMeta{}
	m.dirty = true
}

func (m *syncMeta) set(key string, fm FileMeta) {
	if old, ok := m.Files[key]; ok && old == fm {
		return
	}
	m.Files[key] = fm
	m.dirty = true
}

func (m *syncMeta) drop(key string) {
	if _, ok := m.Files[key]; ok {
		delete(m.Files, key)
		m.dirty = true
	}
}

// markSynced records a successful sync. The timestamp alone is not worth a disk
// write per poll, so it is flushed only when something else changed or enough
// time has passed.
func (m *syncMeta) markSynced(at int64) {
	if at-m.LastSyncTime >= lastSyncPersistEvery.Milliseconds() {
		m.dirty = true
	}
	m.LastSyncTime = at
}

// save writes the state atomically; it is a no-op when nothing changed.
func (m *syncMeta) save() error {
	if !m.dirty {
		return nil
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal sync state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return fmt.Errorf("failed to create sync state dir: %w", err)
	}
	if err := writeFileAtomic(m.path, data, 0o644); err != nil {
		return fmt.Errorf("failed to write sync state: %w", err)
	}
	m.dirty = false
	return nil
}

// remoteIdentity names a backend location for syncMeta.bind. Credentials other
// than the user name are left out so the state file never holds secrets.
func remoteIdentity(cfg domain.SyncConfig, remoteRoot string) string {
	if cfg.ProviderKind() == domain.ProviderGitHub {
		host := "github.com"
		if api := strings.TrimSpace(cfg.GitHubAPIURL); api != "" {
			if u, err := url.Parse(api); err == nil && u.Host != "" {
				host = strings.ToLower(u.Host)
			}
		}
		return "github@" + host + "/" + strings.ToLower(cfg.GitHubOwner) + "/" +
			strings.ToLower(cfg.GitHubRepo) + "@" + cfg.GitHubBranchName() + "|" + remoteRoot
	}
	u, err := url.Parse(cfg.URL)
	if err != nil {
		return cfg.URL + "|" + remoteRoot
	}
	base := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/")
	return cfg.Username + "@" + base + "|" + remoteRoot
}

// normalizeRemoteRoot turns the configured remote folder into a clean absolute
// remote path, defaulting to /mygotion.
func normalizeRemoteRoot(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "/")
	if p == "" {
		return "/mygotion"
	}
	return path.Clean("/" + p)
}

// writeFileAtomic replaces p with data through a same-directory temp file and a
// rename, so concurrent readers (the page store, the asset server) never see a
// half-written file and a crash leaves either the old or the new content.
func writeFileAtomic(p string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, p); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
