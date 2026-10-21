package sync

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"my-gotion/internal/domain"

	"golang.org/x/net/webdav"
)

const (
	pageA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	pageB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	dbA   = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
)

// davServer is an in-process WebDAV server backed by a temp directory, with
// request recording and hooks to play the part of other devices.
type davServer struct {
	t    *testing.T
	root string // directory the server exposes; the engine's remote root is root/mygotion
	srv  *httptest.Server

	mu     sync.Mutex
	reqs   []string                  // "METHOD /path[ depth=N]"
	creds  [2]string                 // when set, requests must carry these Basic credentials
	status func(r *http.Request) int // non-zero answers the request with that status instead of serving it
	before func(r *http.Request)     // runs before a request is served
	mtime  time.Time
}

func newDAVServer(t *testing.T) *davServer {
	t.Helper()
	d := &davServer{t: t, root: t.TempDir(), mtime: time.Now().Add(-time.Hour)}
	dav := &webdav.Handler{FileSystem: webdav.Dir(d.root), LockSystem: webdav.NewMemLS()}
	d.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		entry := r.Method + " " + r.URL.Path
		if depth := r.Header.Get("Depth"); depth != "" {
			entry += " depth=" + depth
		}
		d.reqs = append(d.reqs, entry)
		creds, status, before := d.creds, d.status, d.before
		d.mu.Unlock()

		if creds != ([2]string{}) {
			if user, pass, ok := r.BasicAuth(); !ok || user != creds[0] || pass != creds[1] {
				w.Header().Set("WWW-Authenticate", `Basic realm="dav"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		if before != nil {
			before(r)
		}
		if status != nil {
			if code := status(r); code != 0 {
				http.Error(w, "injected failure", code)
				return
			}
		}
		dav.ServeHTTP(w, r)
	}))
	t.Cleanup(d.srv.Close)
	return d
}

func (d *davServer) url() string { return d.srv.URL }

func (d *davServer) path(rel string) string {
	return filepath.Join(d.root, "mygotion", filepath.FromSlash(rel))
}

// write plays another device saving rel. Every call stamps a strictly newer
// mtime, which is what changes the ETag x/net/webdav derives from it.
func (d *davServer) write(rel, content string) {
	d.t.Helper()
	d.mu.Lock()
	d.mtime = d.mtime.Add(time.Minute)
	stamp := d.mtime
	d.mu.Unlock()
	d.writeAt(rel, content, stamp)
}

// writeAt is write with an explicit mtime.
func (d *davServer) writeAt(rel, content string, stamp time.Time) {
	d.t.Helper()
	p := d.path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		d.t.Fatal(err)
	}
	if err := os.Chtimes(p, stamp, stamp); err != nil {
		d.t.Fatal(err)
	}
}

func (d *davServer) read(rel string) string {
	d.t.Helper()
	data, err := os.ReadFile(d.path(rel))
	if err != nil {
		d.t.Fatalf("remote %s: %v", rel, err)
	}
	return string(data)
}

func (d *davServer) exists(rel string) bool {
	_, err := os.Stat(d.path(rel))
	return err == nil
}

func (d *davServer) requireAuth(user, pass string) {
	d.mu.Lock()
	d.creds = [2]string{user, pass}
	d.mu.Unlock()
}

func (d *davServer) setStatus(f func(r *http.Request) int) {
	d.mu.Lock()
	d.status = f
	d.mu.Unlock()
}

func (d *davServer) setBefore(f func(r *http.Request)) {
	d.mu.Lock()
	d.before = f
	d.mu.Unlock()
}

// count returns how many recorded requests start with prefix, e.g. "PUT ".
func (d *davServer) count(prefix string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, r := range d.reqs {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func (d *davServer) total() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.reqs)
}

// reset forgets recorded requests so a test can assert on one phase.
func (d *davServer) reset() {
	d.mu.Lock()
	d.reqs = nil
	d.mu.Unlock()
}

// workspace is a local data directory plus helpers to edit it like the app would.
type workspace struct {
	t   *testing.T
	dir string
}

func newWorkspace(t *testing.T) *workspace { return &workspace{t: t, dir: t.TempDir()} }

func (w *workspace) path(rel string) string { return filepath.Join(w.dir, filepath.FromSlash(rel)) }

func (w *workspace) write(rel, content string) {
	w.t.Helper()
	p := w.path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *workspace) read(rel string) string {
	w.t.Helper()
	data, err := os.ReadFile(w.path(rel))
	if err != nil {
		w.t.Fatalf("local %s: %v", rel, err)
	}
	return string(data)
}

func (w *workspace) exists(rel string) bool {
	_, err := os.Stat(w.path(rel))
	return err == nil
}

// conflicts lists the conflict copies inside one folder.
func (w *workspace) conflicts(dir string) []string {
	w.t.Helper()
	entries, err := os.ReadDir(w.path(dir))
	if err != nil {
		w.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.Contains(e.Name(), ".conflict-") {
			names = append(names, e.Name())
		}
	}
	return names
}

// engine builds an engine on this workspace that talks to url, with retries
// off unless a test sets retryDelays.
func (w *workspace) engine(url string) *SyncEngine {
	w.t.Helper()
	store := NewConfigStore(w.dir)
	if err := store.Save(domain.SyncConfig{URL: url, Username: "u", Password: "p", RemotePath: "/mygotion", Enabled: true}); err != nil {
		w.t.Fatal(err)
	}
	e := NewSyncEngine(w.dir, store)
	e.deviceName = "testdev"
	e.retryDelays = nil
	w.t.Cleanup(e.Close)
	return e
}

// waitFor polls cond until it holds or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
