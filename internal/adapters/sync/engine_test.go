package sync

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/studio-b12/gowebdav"
	"my-gotion/internal/domain"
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
	defer engine.Close()
	status := engine.GetStatus()
	if status.State != domain.StateSynced {
		t.Errorf("expected initial state domain.StateSynced, got %s", status.State)
	}

	// Test connection with unreachable server (should return error cleanly without panic)
	_, err = engine.TestConnection(cfg)
	if err == nil {
		t.Errorf("expected connection error for dummy url, got nil")
	}
}

func TestTestConnection(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())

	d, err := e.TestConnection(domain.SyncConfig{URL: dav.url(), RemotePath: "/mygotion"})
	if err != nil || d <= 0 {
		t.Fatalf("TestConnection = %v, %v", d, err)
	}
	if _, err := os.Stat(dav.path("")); err != nil {
		t.Errorf("TestConnection should create the remote folder: %v", err)
	}

	if _, err := e.TestConnection(domain.SyncConfig{URL: "ftp://host/dav"}); err == nil {
		t.Errorf("expected an error for a non-http url")
	}
	dav.setStatus(func(*http.Request) int { return http.StatusForbidden })
	if _, err := e.TestConnection(domain.SyncConfig{URL: dav.url()}); err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Errorf("expected an access denied error, got %v", err)
	}
}

func TestRetryableClassification(t *testing.T) {
	status := func(code int) error { return asRemote(gowebdav.NewPathError("PROPFIND", "/x", code)) }
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"local disk error", errors.New("no space left on device"), false},
		{"500", status(500), true},
		{"503", status(503), true},
		{"429", status(429), true},
		{"408", status(408), true},
		{"401", status(401), false},
		{"403", status(403), false},
		{"404", status(404), false},
		{"409", status(409), false},
		{"connection refused", asRemote(&url.Error{Op: "Propfind", URL: "http://x", Err: errors.New("connection refused")}), true},
		{"truncated body", asRemote(io.ErrUnexpectedEOF), true},
		{"timeout", asRemote(context.DeadlineExceeded), true},
		{"canceled", asRemote(&url.Error{Op: "Get", URL: "http://x", Err: context.Canceled}), false},
		{"unparsable url", asRemote(&url.Error{Op: "parse", URL: "::", Err: errors.New("bad")}), false},
		{"remote error wrapped by the engine", errors.Join(errors.New("syncing pages"), status(502)), true},
	} {
		if got := retryable(tc.err); got != tc.want {
			t.Errorf("%s: retryable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRetriesTransientFailuresWithBackoff(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	e.retryDelays = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond}
	rec := record(e)

	// The server is down for the first two attempts and back for the third.
	var pauses atomic.Int32
	e.SetStatusCallback(func(s domain.SyncStatus) {
		rec.mu.Lock()
		rec.statuses = append(rec.statuses, s)
		rec.mu.Unlock()
		if strings.Contains(s.Message, "retrying in") && pauses.Add(1) == 2 {
			dav.setStatus(nil)
		}
	})
	dav.setStatus(func(*http.Request) int { return http.StatusServiceUnavailable })
	ws.write("pages/"+pageA+".json", "v1")
	mustSync(t, e)

	if dav.read("pages/"+pageA+".json") != "v1" {
		t.Errorf("the third try should have uploaded the file")
	}
	var waits []string
	rec.mu.Lock()
	for _, s := range rec.statuses {
		if s.State == domain.StateOffline {
			waits = append(waits, s.Message)
		}
	}
	rec.mu.Unlock()
	if len(waits) != 2 || !strings.Contains(waits[0], "retrying in 10ms (1/3)") || !strings.Contains(waits[1], "retrying in 20ms (2/3)") {
		t.Errorf("expected two backoff statuses of 10ms and 20ms, got %v", waits)
	}
	if n := rec.statusCount(connecting); n != 3 {
		t.Errorf("expected 3 attempts, got %d", n)
	}
	if st := e.GetStatus(); st.State != domain.StateSynced {
		t.Errorf("final status = %+v", st)
	}
}

func TestGivesUpAfterThreeRetries(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	e.retryDelays = []time.Duration{5 * time.Millisecond, 5 * time.Millisecond, 5 * time.Millisecond}
	rec := record(e)
	dav.setStatus(func(*http.Request) int { return http.StatusBadGateway })

	if err := e.SyncNow(); err == nil {
		t.Fatal("expected an error")
	}
	if n := rec.statusCount(connecting); n != 4 {
		t.Errorf("expected the first try plus three retries, got %d attempts", n)
	}
	if st := e.GetStatus(); st.State != domain.StateOffline || !strings.Contains(st.Message, "WebDAV offline") {
		t.Errorf("status = %+v, want offline", st)
	}
}

func TestPermanentFailuresAreNotRetried(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	e.retryDelays = []time.Duration{time.Hour}
	rec := record(e)
	dav.setStatus(func(*http.Request) int { return http.StatusForbidden })

	if err := e.SyncNow(); err == nil {
		t.Fatal("expected an error")
	}
	if n := rec.statusCount(connecting); n != 1 {
		t.Errorf("a 403 must not be retried, got %d attempts", n)
	}
	if st := e.GetStatus(); st.State != domain.StateError || !strings.Contains(st.Message, "access denied") {
		t.Errorf("status = %+v, want an access denied error", st)
	}
}

func TestCloseAbortsARetryPause(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	e.retryDelays = []time.Duration{time.Hour}
	rec := record(e)
	dav.setStatus(func(*http.Request) int { return http.StatusServiceUnavailable })

	done := make(chan error, 1)
	go func() { done <- e.SyncNow() }()
	waitFor(t, "the retry pause", func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		for _, s := range rec.statuses {
			if strings.Contains(s.Message, "retrying in") {
				return true
			}
		}
		return false
	})

	e.Close()
	select {
	case err := <-done:
		if !errors.Is(err, errClosed) {
			t.Errorf("SyncNow = %v, want errClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SyncNow kept sleeping after Close")
	}
	if err := e.SyncNow(); !errors.Is(err, errClosed) {
		t.Errorf("SyncNow after Close = %v, want errClosed", err)
	}
}

func TestCloseAbortsATransferInFlight(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())

	release := make(chan struct{})
	defer close(release)
	dav.setBefore(func(r *http.Request) {
		if r.Method == "PROPFIND" {
			<-release // a server that accepts the request and never answers
		}
	})

	done := make(chan error, 1)
	go func() { done <- e.SyncNow() }()
	waitFor(t, "the hung request", func() bool { return dav.count("PROPFIND ") > 0 })

	e.Close()
	select {
	case err := <-done:
		if !errors.Is(err, errClosed) {
			t.Errorf("SyncNow = %v, want errClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not abort the hung request")
	}
}

func TestDebouncedSyncCoalescesBursts(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	e.debounce = 50 * time.Millisecond
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	for range 5 {
		e.TriggerDebouncedSync()
		time.Sleep(10 * time.Millisecond)
	}
	waitFor(t, "the debounced sync", func() bool { return dav.exists(rel) })
	time.Sleep(150 * time.Millisecond)
	if n := dav.count("PUT "); n != 1 {
		t.Errorf("a burst of triggers must produce one upload, got %d", n)
	}
}

func TestDebouncedSyncRespectsConfigAndClose(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	e.debounce = 20 * time.Millisecond
	ws.write("pages/"+pageA+".json", "v1")

	if err := e.configStore.Save(domain.SyncConfig{URL: dav.url(), Enabled: false}); err != nil {
		t.Fatal(err)
	}
	e.TriggerDebouncedSync()
	time.Sleep(100 * time.Millisecond)
	if n := dav.total(); n != 0 {
		t.Errorf("sync is disabled but %d requests were made", n)
	}

	if err := e.configStore.Save(domain.SyncConfig{URL: dav.url(), Enabled: true}); err != nil {
		t.Fatal(err)
	}
	e.TriggerDebouncedSync()
	e.Close()
	time.Sleep(100 * time.Millisecond)
	if n := dav.total(); n != 0 {
		t.Errorf("a pending run must be cancelled by Close, got %d requests", n)
	}
	e.TriggerDebouncedSync()
	time.Sleep(100 * time.Millisecond)
	if n := dav.total(); n != 0 {
		t.Errorf("a closed engine must not schedule runs, got %d requests", n)
	}
}

func TestStartSyncsAtStartupThenPolls(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	e.pollEvery = 40 * time.Millisecond
	first, second := "pages/"+pageA+".json", "pages/"+pageB+".json"

	dav.write(first, "present at startup")
	e.Start()
	e.Start() // idempotent
	waitFor(t, "the startup sync", func() bool { return ws.exists(first) })

	dav.write(second, "arrives later")
	waitFor(t, "the periodic pull", func() bool { return ws.exists(second) })

	e.Close()
	n := dav.total()
	time.Sleep(120 * time.Millisecond)
	if dav.total() != n {
		t.Errorf("requests continued after Close")
	}
}

func TestCallbackPanicDoesNotKillBackgroundSync(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)
	ws.write(rel, "local")
	dav.write(rel, "remote")
	e.SetConflictCallback(func(string) { panic("boom") })

	e.safeSync() // must not panic
	if st := e.GetStatus(); st.State != domain.StateError || !strings.Contains(st.Message, "boom") {
		t.Errorf("status = %+v, want the crash reported", st)
	}
	done := make(chan error, 1)
	go func() { done <- e.SyncNow() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the next sync should work: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sync lock was left held by the crashed run")
	}
}

func TestSendsCredentialsAndReportsRejection(t *testing.T) {
	dav := newDAVServer(t)
	dav.requireAuth("u", "p")
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)
	if dav.read(rel) != "v1" {
		t.Fatal("sync with valid credentials did not upload")
	}

	wrong := domain.SyncConfig{URL: dav.url(), Username: "u", Password: "wrong", RemotePath: "/mygotion", Enabled: true}
	if err := e.configStore.Save(wrong); err != nil {
		t.Fatal(err)
	}
	e.retryDelays = []time.Duration{time.Hour}
	rec := record(e)
	if err := e.SyncNow(); err == nil {
		t.Fatal("expected an authentication error")
	}
	if n := rec.statusCount(connecting); n != 1 {
		t.Errorf("rejected credentials must not be retried, got %d attempts", n)
	}
	if st := e.GetStatus(); st.State != domain.StateError || !strings.Contains(st.Message, "access denied") {
		t.Errorf("status = %+v, want an access denied error", st)
	}
}
