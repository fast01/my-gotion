---
quick_id: 261018-sxm
slug: add-a-github-sync-provider-adapter-conte
status: complete
date: 2026-10-18
---

# Quick Task 261018-sxm Summary

## Outcome

The sync engine now has two backends behind one contract: the existing WebDAV
folder and a GitHub repository. GitHub is not WebDAV, so the adapter implements
the engine's remote-store operations on the REST Contents and Git Data APIs.

Reconciliation, conflict copies, debouncing, polling and projection rebuilds are
unchanged. A legacy `sync_config.json` without a `provider` field still means
WebDAV.

## Backend

- `internal/sync/config.go` — `provider` (`webdav` default, `github`), GitHub
  owner/repository/branch/token/API URL, provider-aware `Configured()` and
  validation.
- `internal/sync/remote.go` — `remoteStore` interface, WebDAV implementation,
  provider-neutral HTTP status errors, factory.
- `internal/sync/github.go` — Contents API reads/conditional writes and one
  recursive tree per pass. Blob SHA is the ETag, so change detection compares
  content. Stale writes are rejected (409), primary rate-limit 403s become
  retryable 429s, oversized files fail loudly, and deletes are copied into
  `.trash/` before the source is removed. An empty repository is initialized
  with one Contents API PUT (`<folder>/.mygotion-init`), because GitHub returns
  409 on ref endpoints and refuses to create references while there are no
  branches; a configured non-default branch is then created from that commit.
- `internal/sync/meta.go` — sync baselines include the provider (and GitHub
  host/owner/repo/branch), so switching targets never reuses stale history.
- `internal/sync/engine.go` — auto-sync and the debounce gate use
  `Configured()` instead of a WebDAV-only URL check; status labels follow the
  provider; connection tests keep a 5 s deadline.

## UI

`Settings → Sync` gains a provider selector. GitHub shows owner, repository,
branch (default `main`), personal access token and an optional API URL (GitHub
Enterprise or a test server); WebDAV keeps its existing fields. The remote
folder is shared. Test connection enables only when the selected provider has
its required fields.

## Verification

- `go test ./...` — 167 passed in 7 packages, including 11 new GitHub tests
  against an in-process fake REST API: round-trip upload/pull, delete-to-trash,
  conflict copy, stale-write rejection, empty-repo initialization (default and
  configured branch), tree truncation refusal, rate-limit classification,
  oversized file rejection and connection test.
- `go vet ./...` — clean.
- `bun run typecheck` and `bun run build:web` — pass.
- UI smoke: the real React app was rendered in Chromium against a stub bridge;
  the Sync panel shows the provider selector, switches to the GitHub fields,
  defaults the branch to `main`, and enables Test connection once owner,
  repository and token are present. (Native WebKit capture is unavailable on
  this Wayland session, so the preview harness was removed after the check.)

## Limits

- GitHub rejects files larger than 100 MiB; such files fail with an explicit
  error instead of being silently skipped.
- One recursive tree request per pass replaces per-directory listings; a
  `truncated` tree aborts the pass rather than looking like mass deletion.
- Each Contents API write is a commit, and the REST quota is 5,000 requests per
  hour. Large initial syncs may need several passes.
