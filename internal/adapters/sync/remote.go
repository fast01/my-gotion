package sync

import (
	"context"
	"errors"
	"fmt"
	"github.com/studio-b12/gowebdav"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"my-gotion/internal/domain"
	"my-gotion/internal/logging"
)

const (
	dialTimeout   = 10 * time.Second
	headerTimeout = 30 * time.Second
	// requestTimeout caps one whole remote request including its body transfer.
	requestTimeout = 5 * time.Minute
)

// errGone reports that a remote file disappeared between listing and download.
var errGone = errors.New("remote file is gone")

// remoteInfo is what a PROPFIND reports about one remote file.
type remoteInfo struct {
	Size    int64
	ModTime int64 // unix ms; remote timestamps may be coarser than the local clock
	ETag    string
}

func infoOf(fi os.FileInfo) remoteInfo {
	ri := remoteInfo{Size: fi.Size(), ModTime: fi.ModTime().UnixMilli()}
	if e, ok := fi.(interface{ ETag() string }); ok {
		ri.ETag = e.ETag()
	}
	return ri
}

// remoteError marks a failure of the remote exchange itself, as opposed to a
// local disk problem. The distinction decides what a retry may fix.
type remoteError struct{ err error }

func (e *remoteError) Error() string { return e.err.Error() }
func (e *remoteError) Unwrap() error { return e.err }

func asRemote(err error) error {
	if err == nil {
		return nil
	}
	return &remoteError{err: err}
}

// statusError is a provider-neutral HTTP failure. The GitHub adapter returns it
// where the WebDAV client returns its own typed error; retryable handles both.
type statusError struct {
	Status  int
	Message string
}

func (e *statusError) Error() string   { return e.Message }
func (e *statusError) StatusCode() int { return e.Status }
func (e *statusError) HTTPStatus() int { return e.Status }

// retryable reports whether err is a transient remote failure that another
// attempt may fix: transport errors, timeouts, and 408/425/429/5xx answers.
// Authentication, missing-folder, local-disk and cancellation errors are not.
func retryable(err error) bool {
	var re *remoteError
	if !errors.As(err, &re) || errors.Is(err, context.Canceled) {
		return false
	}
	var se gowebdav.StatusError
	if errors.As(err, &se) {
		return retryStatusCode(se.Status)
	}
	var he interface{ StatusCode() int }
	if errors.As(err, &he) {
		return retryStatusCode(he.StatusCode())
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Op == "parse" {
		return false
	}
	return true
}

func retryStatusCode(code int) bool {
	return code == http.StatusRequestTimeout || code == http.StatusTooEarly ||
		code == http.StatusTooManyRequests || code >= 500
}

// describeError turns the terse status errors users hit most into something
// actionable for the status badge.
func describeError(err error) string {
	var se gowebdav.StatusError
	if errors.As(err, &se) && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden) {
		return fmt.Sprintf("access denied (HTTP %d), check the username and password: %v", se.Status, err)
	}
	var he *statusError
	if errors.As(err, &he) {
		return he.Message
	}
	return err.Error()
}

// newTransport builds the HTTP transport shared by all sync runs of one engine.
func newTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   dialTimeout,
		ResponseHeaderTimeout: headerTimeout,
		ExpectContinueTimeout: time.Second,
	}
}

// ctxTransport ties every request to the engine's context, so Close can abort
// a transfer that is in flight, and gives each request its own deadline.
type ctxTransport struct {
	ctx  context.Context
	base http.RoundTripper
}

func (t ctxTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(t.ctx, requestTimeout)
	started := time.Now()
	resp, err := t.base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel()
		// A canceled request is normally the app closing or the dev watcher
		// restarting the backend, not a sync failure.
		if errors.Is(err, context.Canceled) || t.ctx.Err() != nil {
			logger.Debug("http request canceled",
				"method", req.Method,
				"url", logging.SafeURL(req.URL.String()),
				"duration", time.Since(started),
			)
		} else {
			logger.Warn("http request failed",
				"method", req.Method,
				"url", logging.SafeURL(req.URL.String()),
				"duration", time.Since(started),
				"error", err,
			)
		}
		return nil, err
	}
	logger.Debug("http request",
		"method", req.Method,
		"url", logging.SafeURL(req.URL.String()),
		"status", resp.StatusCode,
		"duration", time.Since(started),
	)
	resp.Body = &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

// cancelOnClose keeps a request's context alive until its body is closed.
type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// remoteStore is the slice of file operations the engine needs. Every error it
// returns is tagged with remoteError (or is errGone), which retryable
// classifies.
type remoteStore interface {
	connect() error
	mkdirAll(dir string) error
	list(dir string, include func(name string) bool) (map[string]remoteInfo, error)
	stat(p string) (info remoteInfo, found bool, err error)
	read(p string) ([]byte, error)
	// write stores data at p. prev is the remote version the caller's decision
	// was based on; nil means the caller expects p to be absent. WebDAV always
	// overwrites, GitHub uses it as an optimistic concurrency check.
	write(p string, data []byte, prev *remoteInfo) error
	moveToTrash(p, trashRoot, trashDir string) error
}

// webdavFS is the generic RFC 4918 folder backend.
type webdavFS struct{ c *gowebdav.Client }

func newWebDAVFS(ctx context.Context, cfg domain.SyncConfig, base http.RoundTripper) *webdavFS {
	c := gowebdav.NewClient(cfg.URL, cfg.Username, cfg.Password)
	c.SetTransport(ctxTransport{ctx: ctx, base: base})
	return &webdavFS{c: c}
}

// newRemoteStore picks the backend from the configuration.
func newRemoteStore(ctx context.Context, cfg domain.SyncConfig, base http.RoundTripper) (remoteStore, error) {
	switch cfg.ProviderKind() {
	case domain.ProviderWebDAV:
		return newWebDAVFS(ctx, cfg, base), nil
	case domain.ProviderGitHub:
		return newGitHubFS(ctx, cfg, base)
	default:
		return nil, fmt.Errorf("unknown sync provider %q", cfg.Provider)
	}
}

func (r *webdavFS) connect() error { return asRemote(r.c.Connect()) }

func (r *webdavFS) mkdirAll(dir string) error { return asRemote(r.c.MkdirAll(dir, 0o755)) }

// list returns the files of one remote directory that pass include.
func (r *webdavFS) list(dir string, include func(name string) bool) (map[string]remoteInfo, error) {
	infos, err := r.c.ReadDir(dir)
	if err != nil {
		return nil, asRemote(err)
	}
	files := make(map[string]remoteInfo, len(infos))
	for _, fi := range infos {
		if !fi.IsDir() && include(fi.Name()) {
			files[fi.Name()] = infoOf(fi)
		}
	}
	return files, nil
}

// stat reports a single remote file; found is false when it does not exist.
func (r *webdavFS) stat(p string) (info remoteInfo, found bool, err error) {
	fi, err := r.c.Stat(p)
	if err != nil {
		if gowebdav.IsErrNotFound(err) {
			return remoteInfo{}, false, nil
		}
		return remoteInfo{}, false, asRemote(err)
	}
	// gowebdav hands back a typed nil *File when the reply carried no usable properties.
	if f, ok := fi.(*gowebdav.File); !ok || f == nil {
		return remoteInfo{}, false, nil
	}
	return infoOf(fi), true, nil
}

func (r *webdavFS) read(p string) ([]byte, error) {
	data, err := r.c.Read(p)
	if err != nil {
		if gowebdav.IsErrNotFound(err) {
			return nil, errGone
		}
		return nil, asRemote(err)
	}
	return data, nil
}

func (r *webdavFS) write(p string, data []byte, _ *remoteInfo) error {
	return asRemote(r.c.Write(p, data, 0o644))
}

// trashRootOf returns the trash folder that sits next to the synced folders.
func trashRootOf(remoteRoot, trashDir string) string {
	return path.Join(remoteRoot, trashDir)
}

// moveToTrash renames a remote file into the trash folder instead of deleting
// it, so a propagated delete stays recoverable. A clashing name gets a
// timestamp suffix; the folder layout below the trash root mirrors the
// original, e.g. /mygotion/.trash/pages/<id>.json.<ts>.json.
func (r *webdavFS) moveToTrash(p, trashRoot, trashDir string) error {
	dir := path.Base(path.Dir(p))
	destDir := path.Join(trashRoot, trashDir, dir)
	if err := r.mkdirAll(destDir); err != nil {
		return err
	}
	name := path.Base(p)
	ext := path.Ext(name)
	ts := time.Now().UnixMilli()
	for {
		dest := path.Join(destDir, fmt.Sprintf("%s.%d%s", strings.TrimSuffix(name, ext), ts, ext))
		if _, found, err := r.stat(dest); err != nil {
			return err
		} else if !found {
			return asRemote(r.c.Rename(p, dest, false))
		}
		ts++
	}
}
