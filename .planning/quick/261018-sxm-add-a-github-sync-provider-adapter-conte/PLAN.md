# Quick Task: GitHub sync provider adapter

## Goal

Add a second sync backend to the existing engine so a workspace can sync to a
GitHub repository instead of a WebDAV folder. GitHub has no WebDAV endpoint, so
the adapter implements the engine's remote-store contract over the GitHub REST
API (Contents + Git Data/Trees). The reconciliation algorithm, conflict copies,
debouncing, polling and projection rebuild stay untouched.

## Design

### Config (`internal/sync/config.go`)

```go
type SyncConfig struct {
    Provider     string `json:"provider,omitempty"` // "" | "webdav" | "github"
    URL          string `json:"url"`
    Username     string `json:"username"`
    Password     string `json:"password"`
    RemotePath   string `json:"remotePath"`
    Enabled      bool   `json:"enabled"`
    GitHubToken  string `json:"githubToken,omitempty"`
    GitHubOwner  string `json:"githubOwner,omitempty"`
    GitHubRepo   string `json:"githubRepo,omitempty"`
    GitHubBranch string `json:"githubBranch,omitempty"`
    GitHubAPIURL string `json:"githubApiUrl,omitempty"` // default https://api.github.com; GHES/test override
}
```

- `ProviderKind()` normalizes empty → `"webdav"`.
- `configured()` gates auto-sync/polling: webdav needs `URL`; GitHub needs
  owner, repo and token.
- Validation is provider-aware.

### Remote-store seam (`internal/sync/remote.go`)

- `remoteFS` becomes `remoteStore` interface; the existing WebDAV client becomes
  `webdavFS`.
- `newRemoteStore(ctx, cfg, transport)` is the factory.
- `write(p, data, prev *remoteInfo)`: `prev` is the version the decision was
  based on. WebDAV ignores it; GitHub uses its blob SHA as an optimistic
  precondition. `nil` means "expected absent".
- Error classification accepts a generic `StatusCode() int` error so GitHub
  429/5xx are retried and 4xx auth/conflict errors are not.

### GitHub adapter (`internal/sync/github.go`)

| method | implementation |
|---|---|
| `connect` | `GET /repos/{o}/{r}`; resolve `GET /git/ref/heads/{branch}`; auto-create an orphan initial commit only for an empty repo |
| `mkdirAll` | no-op (git has no directories) |
| `list` | branch → commit → tree (`?recursive=1`), cache per pass; filter direct children by the folder's include func; fail on `truncated` |
| `stat` | `GET /contents/{path}?ref=`, blob SHA as ETag |
| `read` | `GET /contents/{path}` with `Accept: application/vnd.github.raw+json` |
| `write` | `PUT /contents/{path}` base64, `sha` from `prev`; 409/422 → conflict error; >100 MiB rejected |
| `moveToTrash` | read source → create `.trash/...` copy → delete source with its SHA |

- Repo path = remote root (leading `/` stripped) + engine path.
- Every request: Bearer token, `X-GitHub-Api-Version: 2022-11-28`,
  `User-Agent: mygotion-sync`.
- Primary rate-limit 403 (`x-ratelimit-remaining: 0`) is surfaced as 429 so the
  engine retries with its existing backoff.
- `remoteIdentity` includes provider/owner/repo/branch so switching providers
  drops stale baselines.

### UI (`src/components/settings/SettingsModal.tsx`)

- Provider selector: WebDAV / GitHub.
- Conditional fields: WebDAV keeps URL/user/password; GitHub shows owner,
  repository, branch (default `main`), token, optional API URL.
- Remote folder is shared by both.
- Test-connection enablement and blurbs become provider-aware.

### Tests

- Extend the in-process fake server suite with `github_test.go`: fake GitHub
  REST server (contents, refs, commits, trees), covering upload, pull,
  conflict copy, delete-to-trash, conditional-write conflict, rate-limit
  classification, tree truncation and connection test.
- Config round-trip/backward-compat test.
- Existing WebDAV tests must keep passing unchanged.

## Tasks

1. Refactor remote store interface, provider-aware config and engine gates;
   keep WebDAV behavior identical.
2. Implement `github.go` (Contents + Trees + optimistic writes + trash).
3. Add settings UI fields and regenerate `src/mygo.ts`.
4. Add fake GitHub server tests, run `go test ./...` and `bun run typecheck`.
5. Write SUMMARY.md, update STATE.md, commit.

## Acceptance

- A workspace with a GitHub config syncs pages/databases/assets/synced docs
  both ways against the fake server.
- Concurrent remote change causes no silent overwrite (409 → conflict copy on
  the next pass).
- Files >100 MiB fail loudly.
- WebDAV path is unchanged and all existing tests pass.
- `bun run typecheck` passes with the new generated type.
