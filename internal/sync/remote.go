package sync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/studio-b12/gowebdav"
)

const (
	dialTimeout   = 10 * time.Second
	headerTimeout = 30 * time.Second
	// requestTimeout caps one whole WebDAV request including its body transfer.
	requestTimeout = 5 * time.Minute
)

// errGone reports that a remote file disappeared between listing and download.
var errGone = errors.New("remote file is gone")

// remoteInfo is what a PROPFIND reports about one remote file.
type remoteInfo struct {
	Size    int64
	ModTime int64 // unix ms; WebDAV carries second resolution
	ETag    string
}

func infoOf(fi os.FileInfo) remoteInfo {
	ri := remoteInfo{Size: fi.Size(), ModTime: fi.ModTime().UnixMilli()}
	if e, ok := fi.(interface{ ETag() string }); ok {
		ri.ETag = e.ETag()
	}
	return ri
}

// remoteError marks a failure of the WebDAV exchange itself, as opposed to a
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

// retryable reports whether err is a transient WebDAV failure that another
// attempt may fix: transport errors, timeouts, and 408/425/429/5xx answers.
// Authentication, missing-folder, local-disk and cancellation errors are not.
func retryable(err error) bool {
	var re *remoteError
	if !errors.As(err, &re) || errors.Is(err, context.Canceled) {
		return false
	}
	var se gowebdav.StatusError
	if errors.As(err, &se) {
		return se.Status == http.StatusRequestTimeout || se.Status == http.StatusTooEarly ||
			se.Status == http.StatusTooManyRequests || se.Status >= 500
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Op == "parse" {
		return false
	}
	return true
}

// describeError turns the terse gowebdav status errors users hit most into
// something actionable for the status badge.
func describeError(err error) string {
	var se gowebdav.StatusError
	if errors.As(err, &se) && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden) {
		return fmt.Sprintf("access denied (HTTP %d), check the username and password: %v", se.Status, err)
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
	resp, err := t.base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel()
		return nil, err
	}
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

// remoteFS is the slice of WebDAV the engine needs. Every error it returns is
// tagged with remoteError (or is errGone), which retryable classifies.
type remoteFS struct{ c *gowebdav.Client }

func newRemoteFS(ctx context.Context, cfg SyncConfig, base http.RoundTripper) *remoteFS {
	c := gowebdav.NewClient(cfg.URL, cfg.Username, cfg.Password)
	c.SetTransport(ctxTransport{ctx: ctx, base: base})
	return &remoteFS{c: c}
}

func (r *remoteFS) connect() error { return asRemote(r.c.Connect()) }

func (r *remoteFS) mkdirAll(dir string) error { return asRemote(r.c.MkdirAll(dir, 0o755)) }

// list returns the files of one remote directory that pass include.
func (r *remoteFS) list(dir string, include func(name string) bool) (map[string]remoteInfo, error) {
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
func (r *remoteFS) stat(p string) (info remoteInfo, found bool, err error) {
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

func (r *remoteFS) read(p string) ([]byte, error) {
	data, err := r.c.Read(p)
	if err != nil {
		if gowebdav.IsErrNotFound(err) {
			return nil, errGone
		}
		return nil, asRemote(err)
	}
	return data, nil
}

func (r *remoteFS) write(p string, data []byte) error {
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
func (r *remoteFS) moveToTrash(p, trashRoot, trashDir string) error {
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
