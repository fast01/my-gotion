package sync

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"my-gotion/internal/logging"
)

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

const (
	// debounceDelay is how long TriggerDebouncedSync waits for further local
	// writes before it syncs.
	debounceDelay = 3 * time.Second
	// pollInterval is how often the background loop syncs on its own, which is
	// what pulls changes other devices made.
	pollInterval = 60 * time.Second
)

// defaultRetryDelays are the pauses before the 1st, 2nd and 3rd retry of a sync
// that failed on a transient remote error: up to four tries in total.
var defaultRetryDelays = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

var (
	errClosed       = errors.New("sync engine closed")
	errSyncDisabled = errors.New("sync is disabled")
)

// SyncEngine coordinates incremental remote synchronization and conflict copy generation.
type SyncEngine struct {
	baseDir     string
	configStore *ConfigStore
	deviceName  string

	statusMu       sync.RWMutex // guards status and the callbacks
	status         SyncStatus
	onStatusChange func(status SyncStatus)
	onConflict     func(name string)
	onPulled       func(changed []string)

	syncMu sync.Mutex // serializes sync runs; guards meta
	meta   *syncMeta

	lifeMu        sync.Mutex // guards debounceTimer, started, closed, paused
	debounceTimer *time.Timer
	started       bool
	closed        bool
	paused        bool
	ctx           context.Context // canceled by Close; aborts transfers and retry pauses
	cancel        context.CancelFunc
	wg            sync.WaitGroup // background goroutines
	transport     *http.Transport

	// Tunables; tests shorten them.
	debounce    time.Duration
	pollEvery   time.Duration
	retryDelays []time.Duration
}

// NewSyncEngine initializes a new SyncEngine instance. The sync state of the
// previous session is loaded from <baseDir>/sync_meta.json.
func NewSyncEngine(baseDir string, configStore *ConfigStore) *SyncEngine {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "device"
	}
	// Sanitize device name
	deviceName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, hostname)

	meta := loadSyncMeta(filepath.Join(baseDir, metaFileName))
	ctx, cancel := context.WithCancel(context.Background())

	return &SyncEngine{
		baseDir:     baseDir,
		configStore: configStore,
		deviceName:  deviceName,
		meta:        meta,
		ctx:         ctx,
		cancel:      cancel,
		transport:   newTransport(),
		debounce:    debounceDelay,
		pollEvery:   pollInterval,
		retryDelays: defaultRetryDelays,
		status: SyncStatus{
			State:        StateSynced,
			Message:      "Idle",
			LastSyncTime: meta.LastSyncTime,
		},
	}
}

// SetStatusCallback registers a listener called whenever SyncStatus changes.
func (e *SyncEngine) SetStatusCallback(cb func(status SyncStatus)) {
	e.statusMu.Lock()
	e.onStatusChange = cb
	e.statusMu.Unlock()
}

// SetConflictCallback registers a listener called with the file name of every
// conflict copy a sync creates.
func (e *SyncEngine) SetConflictCallback(cb func(name string)) {
	e.statusMu.Lock()
	e.onConflict = cb
	e.statusMu.Unlock()
}

// SetPulledCallback registers a listener called after a sync wrote pages,
// databases or synced-block documents from the server to disk, so the caller
// can rebuild its index and reload open editors. It receives the
// workspace-relative paths written, e.g. "pages/<id>.json".
func (e *SyncEngine) SetPulledCallback(cb func(changed []string)) {
	e.statusMu.Lock()
	e.onPulled = cb
	e.statusMu.Unlock()
}

// GetStatus returns the current sync status.
func (e *SyncEngine) GetStatus() SyncStatus {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()
	return e.status
}

func (e *SyncEngine) update(change func(*SyncStatus)) {
	e.statusMu.Lock()
	change(&e.status)
	st := e.status
	cb := e.onStatusChange
	e.statusMu.Unlock()

	if cb != nil {
		cb(st)
	}
}

func (e *SyncEngine) setStatus(state SyncState, msg string) {
	e.update(func(s *SyncStatus) {
		s.State = state
		s.Message = msg
	})
}

func (e *SyncEngine) setSynced(msg string, at int64) {
	e.update(func(s *SyncStatus) {
		s.State = StateSynced
		s.Message = msg
		s.LastSyncTime = at
	})
}

// providerLabel names the backend in user-facing status messages.
func providerLabel(cfg SyncConfig) string {
	if cfg.ProviderKind() == ProviderGitHub {
		return "GitHub"
	}
	return "WebDAV"
}

// TestConnection checks the configured backend and measures connection latency.
func (e *SyncEngine) TestConnection(cfg SyncConfig) (time.Duration, error) {
	if err := validateConfig(cfg); err != nil {
		return 0, err
	}

	// A settings-panel probe must answer quickly; sync runs keep the longer
	// transfer timeout.
	ctx, cancel := context.WithTimeout(e.ctx, 5*time.Second)
	defer cancel()
	remote, err := newRemoteStore(ctx, cfg, e.transport)
	if err != nil {
		return 0, err
	}

	start := time.Now()
	if err := remote.connect(); err != nil {
		logger.Warn("connection test failed",
			"provider", providerLabel(cfg),
			"remote", remoteLogTarget(cfg),
			"error", err,
		)
		return 0, fmt.Errorf("failed to connect: %s", describeError(err))
	}
	// WebDAV needs its folder created up front; GitHub has no directories.
	_ = remote.mkdirAll(normalizeRemoteRoot(cfg.RemotePath))

	elapsed := time.Since(start)
	logger.Debug("connection test succeeded",
		"provider", providerLabel(cfg),
		"remote", remoteLogTarget(cfg),
		"latency", elapsed,
	)
	return elapsed, nil
}

// remoteLogTarget names the sync destination without credentials or query
// strings, so it is safe to write to the log.
func remoteLogTarget(cfg SyncConfig) string {
	if cfg.ProviderKind() == ProviderGitHub {
		return cfg.GitHubOwner + "/" + cfg.GitHubRepo + "@" + cfg.GitHubBranchName()
	}
	return logging.SafeURL(cfg.URL)
}

func (e *SyncEngine) logPass(cfg SyncConfig, out *outcome, err error, elapsed time.Duration) {
	status := e.GetStatus()
	changes := len(out.pulled) + len(out.removed) + len(out.conflicts) + out.held
	args := []any{
		"provider", providerLabel(cfg),
		"remote", remoteLogTarget(cfg),
		"state", status.State,
		"pulled", len(out.pulled),
		"removed", len(out.removed),
		"conflicts", len(out.conflicts),
		"held", out.held,
		"duration", elapsed,
	}
	switch {
	case err == nil && changes == 0:
		logger.Debug("sync finished", args...)
	case err == nil:
		logger.Info("sync finished with changes", args...)
	case errors.Is(err, errClosed) || errors.Is(err, context.Canceled):
		logger.Debug("sync aborted", append(args, "error", err)...)
	default:
		logger.Error("sync failed", append(args, "error", err)...)
	}
}

// Start runs one sync right away and then one every minute, for as long as sync
// is enabled in the configuration. Each run uploads local changes too, but its
// point is to pull what other devices changed. It does nothing when the engine
// is closed or already started.
func (e *SyncEngine) Start() {
	e.lifeMu.Lock()
	defer e.lifeMu.Unlock()
	if e.closed || e.started {
		return
	}
	e.started = true
	e.wg.Add(1)
	go e.pollLoop()
}

// Pause stops synchronization until Resume, waiting for a run in flight to
// unwind first. Background polls block on the run lock while paused, so nothing
// reads or writes the data directories during a restore. Every Pause must be
// paired with a Resume.
func (e *SyncEngine) Pause() {
	e.lifeMu.Lock()
	if e.closed || e.paused {
		e.lifeMu.Unlock()
		return
	}
	e.paused = true
	if e.debounceTimer != nil {
		e.debounceTimer.Stop()
		e.debounceTimer = nil
	}
	e.lifeMu.Unlock()

	// Taking the run lock waits for a direct SyncNow or a background run.
	e.syncMu.Lock()
}

// Resume lets synchronization continue after Pause. It releases the run lock
// even if the engine was closed while paused, so Close cannot deadlock.
func (e *SyncEngine) Resume() {
	e.lifeMu.Lock()
	if !e.paused {
		e.lifeMu.Unlock()
		return
	}
	e.paused = false
	e.lifeMu.Unlock()
	e.syncMu.Unlock()
}

func (e *SyncEngine) pollLoop() {
	defer e.wg.Done()
	e.safeSync()

	ticker := time.NewTicker(e.pollEvery)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			e.safeSync()
		}
	}
}

// TriggerDebouncedSync schedules a sync run after 3 seconds of idle time.
func (e *SyncEngine) TriggerDebouncedSync() {
	cfg, err := e.configStore.Load()
	if err != nil || !cfg.Enabled || !cfg.Configured() {
		return
	}

	e.lifeMu.Lock()
	defer e.lifeMu.Unlock()
	if e.closed || e.paused {
		return
	}
	if e.debounceTimer != nil {
		e.debounceTimer.Stop()
	}
	e.debounceTimer = time.AfterFunc(e.debounce, e.debouncedSync)
}

func (e *SyncEngine) debouncedSync() {
	e.lifeMu.Lock()
	if e.closed || e.paused {
		e.lifeMu.Unlock()
		return
	}
	e.wg.Add(1)
	e.lifeMu.Unlock()
	defer e.wg.Done()

	e.safeSync()
}

// safeSync runs SyncNow on a background goroutine, where a panic would take the
// whole app down instead of failing one bound call.
func (e *SyncEngine) safeSync() {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("sync panic", "panic", r, "stack", string(debug.Stack()))
			e.setStatus(StateError, fmt.Sprintf("Sync crashed: %v", r))
		}
	}()
	_ = e.SyncNow()
}

// Close stops the background loop and pending debounced runs, aborts a sync in
// progress, and waits for it to unwind. The engine cannot be restarted.
func (e *SyncEngine) Close() {
	e.lifeMu.Lock()
	if e.closed {
		e.lifeMu.Unlock()
		return
	}
	e.closed = true
	if e.debounceTimer != nil {
		e.debounceTimer.Stop()
	}
	e.lifeMu.Unlock()

	e.cancel()
	e.wg.Wait()
	// A SyncNow called directly (the UI's sync button) is not tracked by wg;
	// taking syncMu waits for it to unwind.
	e.syncMu.Lock()
	defer e.syncMu.Unlock()
	e.transport.CloseIdleConnections()
}

// SyncNow executes an immediate bi-directional incremental synchronization.
// Transient remote failures are retried after 1s, 2s and 4s; Close aborts the
// retries and any transfer in flight.
func (e *SyncEngine) SyncNow() error {
	e.syncMu.Lock()
	defer e.syncMu.Unlock()
	if e.ctx.Err() != nil {
		return errClosed
	}

	started := time.Now()
	cfg, _ := e.configStore.Load()
	logger.Debug("sync pass started",
		"provider", providerLabel(cfg),
		"remote", remoteLogTarget(cfg),
		"root", normalizeRemoteRoot(cfg.RemotePath),
	)

	var out outcome
	err := e.attempts(&out)
	if err == nil {
		e.meta.markSynced(time.Now().UnixMilli())
	}
	// Persist first: transferred files must be remembered even if a callback fails.
	if saveErr := e.meta.save(); saveErr != nil && err == nil {
		err = fmt.Errorf("failed to save sync state: %w", saveErr)
	}
	if e.ctx.Err() == nil {
		e.notify(&out)
	}
	reportErr := e.report(err, &out)
	e.logPass(cfg, &out, err, time.Since(started))
	return reportErr
}

// attempts runs syncOnce until it succeeds, fails for good, or runs out of retries.
func (e *SyncEngine) attempts(out *outcome) error {
	for attempt := 0; ; attempt++ {
		cfg, err := e.configStore.Load()
		if err != nil {
			return fmt.Errorf("failed to load sync configuration: %w", err)
		}
		if !cfg.Enabled || !cfg.Configured() {
			return errSyncDisabled
		}

		err = e.syncOnce(cfg, out)
		if err == nil || !retryable(err) || attempt >= len(e.retryDelays) || e.ctx.Err() != nil {
			return err
		}

		delay := e.retryDelays[attempt]
		logger.Warn("sync retry",
			"attempt", attempt+1,
			"of", len(e.retryDelays),
			"delay", delay,
			"error", err,
		)
		e.setStatus(StateOffline, fmt.Sprintf("%s unreachable, retrying in %s (%d/%d): %s",
			providerLabel(cfg), delay, attempt+1, len(e.retryDelays), describeError(err)))
		if !e.pause(delay) {
			return errClosed
		}
	}
}

// pause sleeps for d and reports false if the engine was closed meanwhile.
func (e *SyncEngine) pause(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-e.ctx.Done():
		return false
	}
}

// notify tells the owner what a sync changed locally.
func (e *SyncEngine) notify(out *outcome) {
	e.statusMu.RLock()
	onConflict, onPulled := e.onConflict, e.onPulled
	e.statusMu.RUnlock()

	if onConflict != nil {
		for _, name := range out.conflicts {
			onConflict(name)
		}
	}
	if onPulled != nil && out.notifiesOwner() {
		onPulled(slices.Concat(out.pulled, out.removed))
	}
}

// report publishes the final status of a SyncNow call and maps its error.
func (e *SyncEngine) report(err error, out *outcome) error {
	switch {
	case err == nil:
		msg := "All changes synchronized"
		if n := len(out.conflicts); n > 0 {
			msg = fmt.Sprintf("Synchronized; kept %d local file(s) that conflicted with the server as .conflict copies", n)
		}
		e.setSynced(msg, e.meta.LastSyncTime)
		return nil
	case errors.Is(err, errSyncDisabled):
		if e.GetStatus().State != StateSynced {
			e.setStatus(StateSynced, "Idle")
		}
		return nil
	case e.ctx.Err() != nil:
		return errClosed
	case retryable(err):
		cfg, _ := e.configStore.Load()
		e.setStatus(StateOffline, providerLabel(cfg)+" offline: "+describeError(err))
	default:
		e.setStatus(StateError, "Sync failed: "+describeError(err))
	}
	return err
}

// syncOnce makes one pass over all synced folders.
func (e *SyncEngine) syncOnce(cfg SyncConfig, out *outcome) error {
	if err := validateConfig(cfg); err != nil {
		return err
	}
	remoteRoot := normalizeRemoteRoot(cfg.RemotePath)

	e.setStatus(StateSyncing, "Connecting to "+providerLabel(cfg)+"...")
	remote, err := newRemoteStore(e.ctx, cfg, e.transport)
	if err != nil {
		return err
	}
	if err := remote.connect(); err != nil {
		return err
	}
	e.meta.bind(remoteIdentity(cfg, remoteRoot))

	r := &run{e: e, ctx: e.ctx, remote: remote, remoteRoot: remoteRoot, meta: e.meta, out: out}
	return r.syncAll()
}

// ComputeHash calculates sha256 of data.
func ComputeHash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
