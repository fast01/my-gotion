package sync

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"my-gotion/internal/domain"
)

// githubServer is an in-process GitHub REST API with the endpoints the sync
// adapter uses: repository, refs, commits, recursive trees and contents. Blob
// SHAs are content hashes, so the adapter's optimistic writes behave as they do
// against GitHub without a network.
type githubServer struct {
	t     *testing.T
	srv   *httptest.Server
	token string

	mu            sync.Mutex
	files         map[string][]byte // repository-relative path -> content
	head          string            // commit sha shared by all branches
	refs          map[string]bool   // branch names that exist
	defaultBranch string
	seq           int
	truncated     bool
	requests      []string
}

func newGitHubServer(t *testing.T) *githubServer {
	t.Helper()
	s := &githubServer{
		t:             t,
		token:         "test-token",
		files:         make(map[string][]byte),
		refs:          map[string]bool{"main": true},
		defaultBranch: "main",
	}
	s.head = s.bump()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/{owner}/{repo}", s.handleRepo)
	mux.HandleFunc("GET /repos/{owner}/{repo}/git/ref/heads/{branch...}", s.handleRef)
	mux.HandleFunc("GET /repos/{owner}/{repo}/git/refs/heads", s.handleRefs)
	mux.HandleFunc("POST /repos/{owner}/{repo}/git/refs", s.handleCreateRef)
	mux.HandleFunc("GET /repos/{owner}/{repo}/git/commits/{sha}", s.handleCommit)
	mux.HandleFunc("GET /repos/{owner}/{repo}/git/trees/{sha}", s.handleTree)
	mux.HandleFunc("GET /repos/{owner}/{repo}/contents/{path...}", s.handleGetContents)
	mux.HandleFunc("PUT /repos/{owner}/{repo}/contents/{path...}", s.handlePutContents)
	mux.HandleFunc("DELETE /repos/{owner}/{repo}/contents/{path...}", s.handleDeleteContents)

	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+s.token {
			writeGitHubJSON(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// bump must be called with mu held (or before the server is shared).
func (s *githubServer) bump() string {
	s.seq++
	return fmt.Sprintf("%040x", s.seq)
}

func (s *githubServer) url() string { return s.srv.URL }

func (s *githubServer) writeFile(p, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[p] = []byte(content)
	s.head = s.bump()
}

// empty makes the fake look like a freshly created repository: no branches and
// no commits, which GitHub answers with 409 on ref endpoints.
func (s *githubServer) empty() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.head = ""
	s.refs = map[string]bool{}
}

func (s *githubServer) file(p string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.files[p]
	return string(data), ok
}

func (s *githubServer) paths(prefix string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for p := range s.files {
		if strings.HasPrefix(p, prefix) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func writeGitHubJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func blobSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *githubServer) handleRepo(w http.ResponseWriter, r *http.Request) {
	writeGitHubJSON(w, http.StatusOK, map[string]any{
		"full_name":      r.PathValue("owner") + "/" + r.PathValue("repo"),
		"default_branch": "main",
	})
}

func (s *githubServer) handleCreateRef(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGitHubJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.head == "" {
		writeGitHubJSON(w, http.StatusConflict, map[string]string{"message": "Git Repository is empty."})
		return
	}
	s.refs[strings.TrimPrefix(body.Ref, "refs/heads/")] = true
	writeGitHubJSON(w, http.StatusCreated, map[string]any{
		"ref":    body.Ref,
		"object": map[string]string{"sha": s.head},
	})
}

func (s *githubServer) handleRef(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.head == "" {
		writeGitHubJSON(w, http.StatusConflict, map[string]string{"message": "Git Repository is empty."})
		return
	}
	branch := r.PathValue("branch")
	if !s.refs[branch] {
		writeGitHubJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	writeGitHubJSON(w, http.StatusOK, map[string]any{
		"ref":    "refs/heads/" + branch,
		"object": map[string]string{"sha": s.head, "type": "commit"},
	})
}

func (s *githubServer) handleRefs(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.head == "" {
		writeGitHubJSON(w, http.StatusConflict, map[string]string{"message": "Git Repository is empty."})
		return
	}
	names := make([]string, 0, len(s.refs))
	for name := range s.refs {
		names = append(names, name)
	}
	sort.Strings(names)
	refs := make([]any, 0, len(names))
	for _, name := range names {
		refs = append(refs, map[string]any{
			"ref":    "refs/heads/" + name,
			"object": map[string]string{"sha": s.head},
		})
	}
	writeGitHubJSON(w, http.StatusOK, refs)
}

func (s *githubServer) handleCommit(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeGitHubJSON(w, http.StatusOK, map[string]any{
		"sha":  r.PathValue("sha"),
		"tree": map[string]string{"sha": fmt.Sprintf("%040x", s.seq)},
	})
}

func (s *githubServer) handleTree(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries := make([]any, 0, len(s.files))
	paths := make([]string, 0, len(s.files))
	for p := range s.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		data := s.files[p]
		entries = append(entries, map[string]any{
			"path": p,
			"mode": "100644",
			"type": "blob",
			"sha":  blobSHA(data),
			"size": len(data),
		})
	}
	writeGitHubJSON(w, http.StatusOK, map[string]any{
		"sha":       r.PathValue("sha"),
		"truncated": s.truncated,
		"tree":      entries,
	})
}

func (s *githubServer) handleGetContents(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("path")
	s.mu.Lock()
	data, ok := s.files[p]
	if ok {
		s.mu.Unlock()
		if strings.Contains(r.Header.Get("Accept"), "raw") {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(data)
			return
		}
		writeGitHubJSON(w, http.StatusOK, map[string]any{
			"type":     "file",
			"name":     path.Base(p),
			"path":     p,
			"sha":      blobSHA(data),
			"size":     len(data),
			"encoding": "base64",
			"content":  base64.StdEncoding.EncodeToString(data),
		})
		return
	}

	prefix := p + "/"
	children := make(map[string]bool)
	for key := range s.files {
		if strings.HasPrefix(key, prefix) {
			rest := strings.TrimPrefix(key, prefix)
			children[strings.SplitN(rest, "/", 2)[0]] = true
		}
	}
	s.mu.Unlock()

	if len(children) == 0 {
		writeGitHubJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	names := make([]string, 0, len(children))
	for name := range children {
		names = append(names, name)
	}
	sort.Strings(names)
	entries := make([]any, 0, len(names))
	for _, name := range names {
		entries = append(entries, map[string]any{
			"type": "dir",
			"name": name,
			"path": prefix + name,
		})
	}
	writeGitHubJSON(w, http.StatusOK, entries)
}

func (s *githubServer) handlePutContents(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("path")
	var body struct {
		Content string `json:"content"`
		SHA     string `json:"sha"`
		Branch  string `json:"branch"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGitHubJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	data, err := base64.StdEncoding.DecodeString(body.Content)
	if err != nil {
		writeGitHubJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	existing, exists := s.files[p]
	if exists {
		if body.SHA == "" {
			writeGitHubJSON(w, http.StatusUnprocessableEntity, map[string]string{"message": `Invalid request. "sha" wasn't supplied.`})
			return
		}
		if body.SHA != blobSHA(existing) {
			writeGitHubJSON(w, http.StatusConflict, map[string]string{"message": "sha does not match"})
			return
		}
	} else if body.SHA != "" {
		writeGitHubJSON(w, http.StatusUnprocessableEntity, map[string]string{"message": "sha provided for a missing file"})
		return
	}
	first := s.head == ""
	s.files[p] = data
	s.head = s.bump()
	if first {
		s.refs[s.defaultBranch] = true
	}
	status := http.StatusOK
	if !exists {
		status = http.StatusCreated
	}
	writeGitHubJSON(w, status, map[string]any{
		"content": map[string]any{"sha": blobSHA(data), "size": len(data)},
		"commit":  map[string]string{"sha": s.head},
	})
}

func (s *githubServer) handleDeleteContents(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("path")
	var body struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGitHubJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	data, exists := s.files[p]
	if !exists {
		writeGitHubJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	if body.SHA != blobSHA(data) {
		writeGitHubJSON(w, http.StatusConflict, map[string]string{"message": "sha does not match"})
		return
	}
	delete(s.files, p)
	s.head = s.bump()
	writeGitHubJSON(w, http.StatusOK, map[string]any{"commit": map[string]string{"sha": s.head}})
}

// githubEngine builds an engine on this workspace that syncs to the fake.
func (w *workspace) githubEngine(gh *githubServer) *SyncEngine {
	w.t.Helper()
	store := NewConfigStore(w.dir)
	cfg := domain.SyncConfig{
		Provider:     domain.ProviderGitHub,
		GitHubOwner:  "acme",
		GitHubRepo:   "vault",
		GitHubBranch: "main",
		GitHubToken:  gh.token,
		GitHubAPIURL: gh.url(),
		RemotePath:   "/mygotion",
		Enabled:      true,
	}
	if err := store.Save(cfg); err != nil {
		w.t.Fatal(err)
	}
	e := NewSyncEngine(w.dir, store)
	e.deviceName = "testdev"
	e.retryDelays = nil
	w.t.Cleanup(e.Close)
	return e
}

func (w *workspace) githubAdapter(gh *githubServer) *githubFS {
	w.t.Helper()
	cfg := domain.SyncConfig{
		Provider:     domain.ProviderGitHub,
		GitHubOwner:  "acme",
		GitHubRepo:   "vault",
		GitHubBranch: "main",
		GitHubToken:  gh.token,
		GitHubAPIURL: gh.url(),
		RemotePath:   "/mygotion",
	}
	fs, err := newGitHubFS(context.Background(), cfg, http.DefaultTransport)
	if err != nil {
		w.t.Fatal(err)
	}
	return fs
}

func TestGitHubConfigDefaultsAndValidation(t *testing.T) {
	dir := t.TempDir()
	// A configuration written before providers existed still means WebDAV.
	legacy := `{"url":"https://dav.example.com/dav/","username":"u","password":"p","remotePath":"/mygotion","enabled":true}`
	if err := os.WriteFile(filepath.Join(dir, "sync_config.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewConfigStore(dir)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProviderKind() != domain.ProviderWebDAV || !cfg.Configured() {
		t.Errorf("legacy config = %+v, want an enabled webdav provider", cfg)
	}
	if err := domain.ValidateConfig(cfg); err != nil {
		t.Errorf("legacy config should validate: %v", err)
	}

	gh := domain.SyncConfig{
		Provider:     domain.ProviderGitHub,
		GitHubOwner:  "acme",
		GitHubRepo:   "vault",
		GitHubToken:  "token",
		GitHubBranch: "",
		RemotePath:   "/mygotion",
		Enabled:      true,
	}
	if !gh.Configured() {
		t.Error("github config with owner/repo/token should be configured")
	}
	if gh.GitHubBranchName() != "main" {
		t.Errorf("default branch = %q, want main", gh.GitHubBranchName())
	}
	if err := domain.ValidateConfig(gh); err != nil {
		t.Errorf("github config should validate: %v", err)
	}
	if err := store.Save(gh); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.ProviderKind() != domain.ProviderGitHub || reloaded.GitHubAPIURL != gh.GitHubAPIURL || reloaded.GitHubRepo != "vault" {
		t.Errorf("github config round-trip = %+v", reloaded)
	}

	missingToken := gh
	missingToken.GitHubToken = ""
	if missingToken.Configured() {
		t.Error("github config without a token must not be configured")
	}
	if err := domain.ValidateConfig(missingToken); err == nil {
		t.Error("expected a validation error for a missing token")
	}
}

func TestGitHubRemoteIdentityIncludesProvider(t *testing.T) {
	webdavCfg := domain.SyncConfig{URL: "https://dav.example.com/dav/", Username: "u"}
	githubCfg := domain.SyncConfig{
		Provider: domain.ProviderGitHub, GitHubOwner: "Acme", GitHubRepo: "Vault",
		GitHubBranch: "main", GitHubAPIURL: "https://api.github.com",
	}
	if remoteIdentity(webdavCfg, "/mygotion") == remoteIdentity(githubCfg, "/mygotion") {
		t.Error("different providers must not share a sync baseline")
	}
	if got := remoteIdentity(githubCfg, "/mygotion"); !strings.Contains(got, "github@api.github.com/acme/vault@main") {
		t.Errorf("identity = %q", got)
	}
}

func TestGitHubSyncRoundTrip(t *testing.T) {
	gh := newGitHubServer(t)
	ws := newWorkspace(t)
	e := ws.githubEngine(gh)

	local := `{"title":"local"}`
	ws.write("pages/"+pageA+".json", local)
	if err := e.SyncNow(); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	if got, ok := gh.file("mygotion/pages/" + pageA + ".json"); !ok || got != local {
		t.Fatalf("uploaded page = %q, %v", got, ok)
	}

	remote := `{"title":"remote"}`
	gh.writeFile("mygotion/pages/"+pageB+".json", remote)
	if err := e.SyncNow(); err != nil {
		t.Fatalf("pull sync: %v", err)
	}
	if got := ws.read("pages/" + pageB + ".json"); got != remote {
		t.Errorf("pulled page = %q, want %q", got, remote)
	}

	if err := os.Remove(ws.path("pages/" + pageA + ".json")); err != nil {
		t.Fatal(err)
	}
	if err := e.SyncNow(); err != nil {
		t.Fatalf("delete sync: %v", err)
	}
	if _, ok := gh.file("mygotion/pages/" + pageA + ".json"); ok {
		t.Error("the deleted page still exists on the remote")
	}
	trashed := gh.paths("mygotion/.trash/pages/" + pageA)
	if len(trashed) != 1 {
		t.Fatalf("remote trash = %v, want one copy", trashed)
	}
	if got, _ := gh.file(trashed[0]); got != local {
		t.Errorf("trashed content = %q, want %q", got, local)
	}
}

func TestGitHubConflictKeepsLocalCopy(t *testing.T) {
	gh := newGitHubServer(t)
	ws := newWorkspace(t)
	e := ws.githubEngine(gh)

	ws.write("pages/"+pageA+".json", `{"v":1}`)
	if err := e.SyncNow(); err != nil {
		t.Fatal(err)
	}

	ws.write("pages/"+pageA+".json", `{"v":2}`)
	gh.writeFile("mygotion/pages/"+pageA+".json", `{"v":3}`)

	var conflicts []string
	e.SetConflictCallback(func(name string) { conflicts = append(conflicts, name) })
	if err := e.SyncNow(); err != nil {
		t.Fatalf("conflict sync: %v", err)
	}

	if got := ws.read("pages/" + pageA + ".json"); got != `{"v":3}` {
		t.Errorf("main file = %q, want the remote version", got)
	}
	copies := ws.conflicts("pages")
	if len(copies) != 1 {
		t.Fatalf("conflict copies = %v, want one", copies)
	}
	if got := ws.read("pages/" + copies[0]); got != `{"v":2}` {
		t.Errorf("conflict content = %q, want the local version", got)
	}
	if len(conflicts) != 1 || conflicts[0] != copies[0] {
		t.Errorf("conflict callback = %v, want %v", conflicts, copies)
	}
}

func TestGitHubWriteRejectsStaleVersion(t *testing.T) {
	gh := newGitHubServer(t)
	ws := newWorkspace(t)
	fs := ws.githubAdapter(gh)
	if err := fs.connect(); err != nil {
		t.Fatal(err)
	}

	remote := "/mygotion/pages/" + pageA + ".json"
	if err := fs.write(remote, []byte("one"), nil); err != nil {
		t.Fatal(err)
	}
	prev, found, err := fs.stat(remote)
	if err != nil || !found {
		t.Fatalf("stat = %+v, %v, %v", prev, found, err)
	}

	// Another device writes between our listing and our upload.
	gh.writeFile("mygotion/pages/"+pageA+".json", "two")
	if err := fs.write(remote, []byte("three"), &prev); statusOf(err) != http.StatusConflict {
		t.Fatalf("stale write error = %v, want a conflict", err)
	}
	if got, _ := gh.file("mygotion/pages/" + pageA + ".json"); got != "two" {
		t.Errorf("remote content = %q, want the concurrent write", got)
	}
}

func TestGitHubEmptyRepoInitializesBranch(t *testing.T) {
	gh := newGitHubServer(t)
	gh.empty()

	ws := newWorkspace(t)
	fs := ws.githubAdapter(gh)
	if err := fs.connect(); err != nil {
		t.Fatalf("connect to an empty repo: %v", err)
	}
	gh.mu.Lock()
	head, mainRef := gh.head, gh.refs["main"]
	gh.mu.Unlock()
	if head == "" || !mainRef {
		t.Fatalf("connect should initialize the default branch (head=%q, ref=%v)", head, mainRef)
	}
	if _, ok := gh.file("mygotion/.mygotion-init"); !ok {
		t.Error("initialization should create the marker file through the Contents API")
	}

	// The first real sync must write into that freshly created branch.
	content := `{"title":"first"}`
	ws.write("pages/"+pageA+".json", content)
	e := ws.githubEngine(gh)
	if err := e.SyncNow(); err != nil {
		t.Fatalf("first sync into an empty repo: %v", err)
	}
	if got, ok := gh.file("mygotion/pages/" + pageA + ".json"); !ok || got != content {
		t.Errorf("uploaded page = %q, %v, want %q", got, ok, content)
	}
}

func TestGitHubEmptyRepoCreatesConfiguredBranch(t *testing.T) {
	gh := newGitHubServer(t)
	gh.empty()

	cfg := domain.SyncConfig{
		Provider:     domain.ProviderGitHub,
		GitHubOwner:  "acme",
		GitHubRepo:   "vault",
		GitHubBranch: "vault",
		GitHubToken:  gh.token,
		GitHubAPIURL: gh.url(),
		RemotePath:   "/mygotion",
	}
	fs, err := newGitHubFS(context.Background(), cfg, http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	gh.mu.Lock()
	created := gh.refs["vault"]
	gh.mu.Unlock()
	if !created {
		t.Fatal("connect should create the configured branch after initializing the default branch")
	}
	if err := fs.connect(); err != nil {
		t.Errorf("a second connect should find the branch: %v", err)
	}
}

func TestGitHubTruncatedTreeIsFatal(t *testing.T) {
	gh := newGitHubServer(t)
	gh.mu.Lock()
	gh.truncated = true
	gh.mu.Unlock()

	ws := newWorkspace(t)
	fs := ws.githubAdapter(gh)
	if _, err := fs.list("/mygotion/pages", func(string) bool { return true }); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("list = %v, want a truncation error", err)
	}
	// A repeated list in the same pass must fail the same way, never look empty.
	if _, err := fs.list("/mygotion/pages", func(string) bool { return true }); err == nil {
		t.Fatal("a cached tree failure must not become an empty listing")
	}
}

func TestGitHubRateLimitClassification(t *testing.T) {
	header := http.Header{}
	header.Set("X-RateLimit-Remaining", "0")
	header.Set("X-RateLimit-Reset", "1893456000")
	limited := asRemote(githubHTTPError("GET /x", http.StatusForbidden, header, []byte(`{"message":"API rate limit exceeded"}`)))
	if statusOf(limited) != http.StatusTooManyRequests || !retryable(limited) {
		t.Errorf("rate limit error = %v (status %d), want a retryable 429", limited, statusOf(limited))
	}
	if !strings.Contains(describeError(limited), "rate limit") {
		t.Errorf("describeError = %q", describeError(limited))
	}

	denied := asRemote(githubHTTPError("GET /x", http.StatusUnauthorized, http.Header{}, []byte(`{"message":"Bad credentials"}`)))
	if retryable(denied) {
		t.Error("a 401 must not be retried")
	}
	if !strings.Contains(describeError(denied), "access denied") {
		t.Errorf("describeError = %q", describeError(denied))
	}

	conflict := asRemote(githubHTTPError("PUT /x", http.StatusConflict, http.Header{}, []byte(`{"message":"sha does not match"}`)))
	if retryable(conflict) {
		t.Error("a 409 must not be retried")
	}
}

func TestGitHubRejectsOversizedFiles(t *testing.T) {
	gh := newGitHubServer(t)
	ws := newWorkspace(t)
	fs := ws.githubAdapter(gh)
	if err := fs.connect(); err != nil {
		t.Fatal(err)
	}

	data := make([]byte, githubMaxFileSize+1)
	err := fs.write("/mygotion/assets/big.bin", data, nil)
	if statusOf(err) != http.StatusBadRequest || !strings.Contains(err.Error(), "100 MiB") {
		t.Fatalf("write = %v, want a 100 MiB limit error", err)
	}
}

func TestGitHubTestConnection(t *testing.T) {
	gh := newGitHubServer(t)
	ws := newWorkspace(t)
	e := ws.githubEngine(gh)

	cfg, err := NewConfigStore(ws.dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	latency, err := e.TestConnection(cfg)
	if err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if latency <= 0 {
		t.Errorf("latency = %v", latency)
	}

	bad := cfg
	bad.GitHubToken = "wrong"
	if _, err := e.TestConnection(bad); err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Errorf("TestConnection with a bad token = %v, want access denied", err)
	}
}
