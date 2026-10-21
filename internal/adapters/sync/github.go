package sync

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"my-gotion/internal/domain"
)

const (
	defaultGitHubAPI = "https://api.github.com"
	// githubMaxFileSize is GitHub's hard per-file limit: files larger than
	// 100 MiB are rejected by the repository itself.
	githubMaxFileSize = 100 << 20
	githubAPIVersion  = "2022-11-28"
	githubUserAgent   = "mygotion-sync"
)

// githubFS implements remoteStore on GitHub's REST API. GitHub has no WebDAV
// endpoint, so the engine's file operations map onto the Contents API
// (per-file reads and conditional writes) and the Git Data API (one tree
// listing per pass instead of a request per folder entry).
type githubFS struct {
	ctx    context.Context
	api    *url.URL
	client *http.Client
	owner  string
	repo   string
	branch string
	root   string
	token  string

	treeLoaded bool
	treeErr    error
	tree       map[string]githubTreeEntry
}

type githubTreeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
}

func newGitHubFS(ctx context.Context, cfg domain.SyncConfig, base http.RoundTripper) (*githubFS, error) {
	owner := strings.TrimSpace(cfg.GitHubOwner)
	repo := strings.TrimSpace(cfg.GitHubRepo)
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("github owner and repository are required")
	}
	if strings.TrimSpace(cfg.GitHubToken) == "" {
		return nil, fmt.Errorf("github token is required")
	}

	api := strings.TrimSpace(cfg.GitHubAPIURL)
	if api == "" {
		api = defaultGitHubAPI
	}
	u, err := url.Parse(api)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid github api url %q: expected http(s)://host/api/v3", api)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""

	return &githubFS{
		ctx:    ctx,
		api:    u,
		client: &http.Client{Transport: ctxTransport{ctx: ctx, base: base}},
		owner:  owner,
		repo:   repo,
		branch: cfg.GitHubBranchName(),
		root:   githubPath(normalizeRemoteRoot(cfg.RemotePath)),
		token:  strings.TrimSpace(cfg.GitHubToken),
	}, nil
}

// githubPath turns an engine path like /mygotion/pages/a.json into the
// repository-relative path mygotion/pages/a.json.
func githubPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return strings.TrimPrefix(path.Clean("/"+p), "/")
}

func (g *githubFS) endpoint(parts ...string) string {
	u := *g.api
	segments := make([]string, 0, 8)
	if u.Path != "" {
		segments = append(segments, strings.Trim(u.Path, "/"))
	}
	for _, part := range parts {
		for _, segment := range strings.Split(strings.Trim(part, "/"), "/") {
			if segment != "" {
				segments = append(segments, segment)
			}
		}
	}
	u.Path = "/" + strings.Join(segments, "/")
	u.RawPath = ""
	return u.String()
}

// do performs one API request. Every non-2xx answer becomes a *statusError so
// retryable and describeError can classify it like a WebDAV failure.
func (g *githubFS) do(method, endpoint string, query url.Values, body any, accept string) ([]byte, http.Header, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(g.ctx, method, endpoint, reader)
	if err != nil {
		return nil, nil, err
	}
	if query != nil {
		req.URL.RawQuery = query.Encode()
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	req.Header.Set("User-Agent", githubUserAgent)

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, resp.Header, githubHTTPError(method+" "+endpoint, resp.StatusCode, resp.Header, data)
	}
	return data, resp.Header, nil
}

func githubHTTPError(op string, status int, header http.Header, body []byte) error {
	var payload struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &payload)
	msg := strings.TrimSpace(payload.Message)
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	if msg == "" {
		msg = http.StatusText(status)
	}

	// GitHub answers a spent primary quota with 403, not 429. Surface it as
	// 429 so the engine's existing backoff applies.
	if status == http.StatusForbidden && header.Get("X-RateLimit-Remaining") == "0" {
		status = http.StatusTooManyRequests
		msg = "GitHub rate limit reached"
		if reset := header.Get("X-RateLimit-Reset"); reset != "" {
			if ts, err := strconv.ParseInt(reset, 10, 64); err == nil {
				msg += "; resets at " + time.Unix(ts, 0).Format(time.RFC3339)
			}
		}
	}

	switch status {
	case http.StatusUnauthorized:
		msg = "github access denied (HTTP 401), check the token: " + msg
	case http.StatusForbidden:
		msg = "github access denied (HTTP 403): " + msg
	case http.StatusNotFound:
		msg = "github not found: " + msg
	}
	return &statusError{Status: status, Message: op + ": " + msg}
}

// statusOf returns the HTTP status carried by err, or 0.
func statusOf(err error) int {
	var se *statusError
	if errors.As(err, &se) {
		return se.Status
	}
	return 0
}

func (g *githubFS) connect() error {
	repoData, _, err := g.do(http.MethodGet, g.endpoint("repos", g.owner, g.repo), nil, nil, "")
	if err != nil {
		return asRemote(err)
	}
	var repo struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(repoData, &repo); err != nil {
		return asRemote(fmt.Errorf("decode github repository: %w", err))
	}
	defaultBranch := strings.TrimSpace(repo.DefaultBranch)
	if defaultBranch == "" {
		defaultBranch = "main"
	}

	_, refErr := g.headRef()
	if refErr == nil {
		return nil
	}
	// GitHub answers a missing ref with 404, but an empty repository with 409
	// "Git Repository is empty." on the same endpoint.
	if code := statusOf(refErr); code != http.StatusNotFound && code != http.StatusConflict {
		return asRemote(refErr)
	}

	refs, err := g.listBranches()
	if err != nil {
		return asRemote(err)
	}
	if len(refs) > 0 {
		return asRemote(&statusError{
			Status:  http.StatusNotFound,
			Message: fmt.Sprintf("branch %q not found in %s/%s; set an existing branch", g.branch, g.owner, g.repo),
		})
	}
	return asRemote(g.initRepository(defaultBranch))
}

func (g *githubFS) headRef() (string, error) { return g.refSHA(g.branch) }

func (g *githubFS) refSHA(branch string) (string, error) {
	data, _, err := g.do(http.MethodGet, g.endpoint("repos", g.owner, g.repo, "git", "ref", "heads", branch), nil, nil, "")
	if err != nil {
		return "", err
	}
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := json.Unmarshal(data, &ref); err != nil {
		return "", fmt.Errorf("decode github ref: %w", err)
	}
	if ref.Object.SHA == "" {
		return "", fmt.Errorf("github ref heads/%s has no commit", branch)
	}
	return ref.Object.SHA, nil
}

func (g *githubFS) listBranches() ([]string, error) {
	data, _, err := g.do(http.MethodGet, g.endpoint("repos", g.owner, g.repo, "git", "refs", "heads"), nil, nil, "")
	if err != nil {
		if statusOf(err) == http.StatusConflict { // empty repository
			return nil, nil
		}
		return nil, err
	}
	var refs []struct {
		Ref string `json:"ref"`
	}
	if err := json.Unmarshal(data, &refs); err != nil {
		return nil, fmt.Errorf("decode github refs: %w", err)
	}
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, strings.TrimPrefix(ref.Ref, "refs/heads/"))
	}
	return names, nil
}

// initRepository creates the first commit through the Contents API: GitHub
// refuses to create references while a repository has no branches, so the
// Git Data API cannot bootstrap an empty repository.
func (g *githubFS) initRepository(defaultBranch string) error {
	initPath := path.Join(g.root, ".mygotion-init")
	data, _, err := g.do(http.MethodPut, g.endpoint("repos", g.owner, g.repo, "contents", initPath), nil, map[string]any{
		"message": "mygotion: initialize repository",
		"content": base64.StdEncoding.EncodeToString([]byte("Initialized by MyGotion sync.\n")),
	}, "")
	if err != nil {
		// Another device may have initialized the repository concurrently.
		if code := statusOf(err); code == http.StatusConflict || code == http.StatusUnprocessableEntity {
			if g.branch == defaultBranch {
				if _, headErr := g.headRef(); headErr == nil {
					return nil
				}
			} else if sha, headErr := g.refSHA(defaultBranch); headErr == nil {
				return g.createBranchRef(sha)
			}
		}
		return err
	}

	var result struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("decode github contents: %w", err)
	}
	logger.Info("initialized empty GitHub repository",
		"repo", g.owner+"/"+g.repo,
		"default_branch", defaultBranch,
		"branch", g.branch,
	)
	sha := result.Commit.SHA
	if sha == "" {
		sha, err = g.refSHA(defaultBranch)
		if err != nil {
			return fmt.Errorf("github initialized the repository but returned no commit: %w", err)
		}
	}
	if g.branch == defaultBranch {
		return nil
	}
	return g.createBranchRef(sha)
}

func (g *githubFS) createBranchRef(sha string) error {
	_, _, err := g.do(http.MethodPost, g.endpoint("repos", g.owner, g.repo, "git", "refs"), nil, map[string]any{
		"ref": "refs/heads/" + g.branch,
		"sha": sha,
	}, "")
	if err != nil {
		// A concurrent create is success as long as the ref exists now.
		if _, headErr := g.headRef(); headErr == nil {
			return nil
		}
		return err
	}
	return nil
}

func (g *githubFS) mkdirAll(string) error { return nil }

func (g *githubFS) list(dir string, include func(name string) bool) (map[string]remoteInfo, error) {
	if err := g.loadTree(); err != nil {
		return nil, asRemote(err)
	}

	repoDir := githubPath(dir)
	prefix := ""
	if repoDir != "" {
		prefix = repoDir + "/"
	}
	files := make(map[string]remoteInfo)
	for p, entry := range g.tree {
		if entry.Type != "blob" || !strings.HasPrefix(p, prefix) {
			continue
		}
		name := strings.TrimPrefix(p, prefix)
		if name == "" || strings.Contains(name, "/") || !include(name) {
			continue
		}
		files[name] = remoteInfo{Size: entry.Size, ETag: entry.SHA}
	}
	return files, nil
}

// loadTree reads the whole branch tree once per sync pass. One recursive tree
// request replaces a request per directory and avoids the Contents API's
// 1,000-entry directory cap, which would otherwise look like mass deletion.
func (g *githubFS) loadTree() error {
	if g.treeLoaded {
		return g.treeErr
	}
	g.treeLoaded = true
	g.treeErr = g.fetchTree()
	return g.treeErr
}

func (g *githubFS) fetchTree() error {
	head, err := g.headRef()
	if err != nil {
		return err
	}
	commitData, _, err := g.do(http.MethodGet, g.endpoint("repos", g.owner, g.repo, "git", "commits", head), nil, nil, "")
	if err != nil {
		return err
	}
	var commit struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := json.Unmarshal(commitData, &commit); err != nil {
		return fmt.Errorf("decode github commit: %w", err)
	}

	treeData, _, err := g.do(http.MethodGet, g.endpoint("repos", g.owner, g.repo, "git", "trees", commit.Tree.SHA), url.Values{"recursive": {"1"}}, nil, "")
	if err != nil {
		return err
	}
	var tree struct {
		Truncated bool              `json:"truncated"`
		Tree      []githubTreeEntry `json:"tree"`
	}
	if err := json.Unmarshal(treeData, &tree); err != nil {
		return fmt.Errorf("decode github tree: %w", err)
	}
	if tree.Truncated {
		return fmt.Errorf("github tree for %s/%s@%s is truncated; refusing to sync a partial listing", g.owner, g.repo, g.branch)
	}

	entries := make(map[string]githubTreeEntry, len(tree.Tree))
	for _, entry := range tree.Tree {
		if entry.Type == "blob" {
			entries[entry.Path] = entry
		}
	}
	g.tree = entries
	return nil
}

func (g *githubFS) stat(p string) (remoteInfo, bool, error) {
	data, _, err := g.do(http.MethodGet, g.endpoint("repos", g.owner, g.repo, "contents", githubPath(p)), url.Values{"ref": {g.branch}}, nil, "")
	if err != nil {
		if statusOf(err) == http.StatusNotFound {
			return remoteInfo{}, false, nil
		}
		return remoteInfo{}, false, asRemote(err)
	}

	var file struct {
		Type string `json:"type"`
		SHA  string `json:"sha"`
		Size int64  `json:"size"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		// A directory is returned as a JSON array; it is not a file.
		if strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
			return remoteInfo{}, false, nil
		}
		return remoteInfo{}, false, asRemote(fmt.Errorf("decode github contents: %w", err))
	}
	if file.Type != "file" || file.SHA == "" {
		return remoteInfo{}, false, nil
	}
	return remoteInfo{Size: file.Size, ETag: file.SHA}, true, nil
}

func (g *githubFS) read(p string) ([]byte, error) {
	data, _, err := g.do(http.MethodGet, g.endpoint("repos", g.owner, g.repo, "contents", githubPath(p)),
		url.Values{"ref": {g.branch}}, nil, "application/vnd.github.raw+json")
	if err != nil {
		if statusOf(err) == http.StatusNotFound {
			return nil, errGone
		}
		return nil, asRemote(err)
	}
	return data, nil
}

func (g *githubFS) write(p string, data []byte, prev *remoteInfo) error {
	if int64(len(data)) > githubMaxFileSize {
		return asRemote(&statusError{
			Status:  http.StatusBadRequest,
			Message: fmt.Sprintf("GitHub rejects files larger than 100 MiB: %s is %d bytes", p, len(data)),
		})
	}

	payload := map[string]string{
		"message": "mygotion: sync " + githubPath(p),
		"content": base64.StdEncoding.EncodeToString(data),
		"branch":  g.branch,
	}
	if prev != nil {
		if prev.ETag == "" {
			return asRemote(&statusError{
				Status:  http.StatusConflict,
				Message: fmt.Sprintf("remote %s has no content hash to guard the write; it will be reconciled on the next sync", p),
			})
		}
		payload["sha"] = prev.ETag
	}

	if _, _, err := g.do(http.MethodPut, g.endpoint("repos", g.owner, g.repo, "contents", githubPath(p)), nil, payload, ""); err != nil {
		if statusOf(err) == http.StatusConflict || statusOf(err) == http.StatusUnprocessableEntity {
			return asRemote(&statusError{
				Status:  http.StatusConflict,
				Message: fmt.Sprintf("remote %s changed concurrently; it will be reconciled on the next sync", p),
			})
		}
		return asRemote(err)
	}
	return nil
}

func (g *githubFS) delete(p, sha string) error {
	payload := map[string]string{
		"message": "mygotion: trash " + githubPath(p),
		"sha":     sha,
		"branch":  g.branch,
	}
	_, _, err := g.do(http.MethodDelete, g.endpoint("repos", g.owner, g.repo, "contents", githubPath(p)), nil, payload, "")
	if err != nil {
		if statusOf(err) == http.StatusNotFound {
			return nil
		}
		return err
	}
	return nil
}

func (g *githubFS) moveToTrash(p, trashRoot, trashDir string) error {
	data, err := g.read(p)
	if errors.Is(err, errGone) {
		return nil
	}
	if err != nil {
		return err
	}

	destDir := path.Join(trashRoot, trashDir, path.Base(path.Dir(p)))
	name := path.Base(p)
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	ts := time.Now().UnixMilli()
	for {
		dest := path.Join(destDir, fmt.Sprintf("%s.%d%s", stem, ts, ext))
		_, found, err := g.stat(dest)
		if err != nil {
			return err
		}
		if found {
			ts++
			continue
		}
		if err := g.write(dest, data, nil); err != nil {
			if statusOf(err) == http.StatusConflict {
				ts++
				continue
			}
			return err
		}
		break
	}

	cur, found, err := g.stat(p)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	return asRemote(g.delete(p, cur.ETag))
}
