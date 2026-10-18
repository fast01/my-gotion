---
quick_id: 261018-u5y
slug: add-structured-rotating-file-logging-wit
status: complete
date: 2026-10-18
---

# Quick Task 261018-u5y Summary

## Outcome

MyGotion now has one structured logger shared by the Go backend and the webview.
Records go to stderr and to `<user data>/mygotion/logs/mygotion.log`, outside the
synced workspace, so debugging never creates sync noise.

## Backend

- `internal/logging` — `log/slog` setup with text (default) or JSON output,
  10 MiB files and five backups, mutex-guarded rotation, and a persisted level
  (`<log dir>/logging.json`).
- Levels: `debug`, `info`, `warn`, `error`. Runtime control via `SetLevel`,
  environment overrides (`MYGOTION_LOG_LEVEL`, `MYGOTION_LOG_DIR`,
  `MYGOTION_LOG_FORMAT`, `MYGOTION_LOG_CONSOLE`).
- Component loggers resolve the live handler on every call, so package-level
  loggers created before setup still follow the configured sink. Every record
  carries `component` and the real `caller` (`file:line`), not the wrapper.
- `SafeURL` removes userinfo, query and fragment before a URL is logged.

## Instrumentation

- App: startup (OS, arch, Go version, log path), window ready, fatal startup and
  shutdown errors.
- Storage: workspace ready/created/renamed/switched/restored, index rebuild
  duration and database count, background rebuild failures.
- Sync: pass start (debug), completion (info only when files changed), failures,
  retries, connection-test latency, conflict copies, file upload/pull and trash
  moves at debug, panic stack on recover.
- HTTP: every sync request at debug with method, redacted URL, status and
  duration; network failures at warn.
- GitHub: empty-repository initialization.
- Frontend: `src/lib/logger.ts` forwards `log.error/warn/info/debug` to
  `LogService.Write` and mirrors to the dev console; `window.error` and
  `unhandledrejection` are forwarded; React Query cache errors are logged; all
  previous `console.error` call sites now use the logger.

## UI

`Settings → Logs` shows the current level, the log file path, and an
`Open folder` button, with an explanation of debug mode and rotation. The level
selector persists through `LogService.SetLevel`.

## Verification

- `internal/logging` tests: level filtering, persisted level across restarts,
  invalid-level rejection, rotation backup cap, 8×50 concurrent writes with no
  dropped records, redaction, console-only setup, caller attribution.
- `go test ./...` — 173 passed in 8 packages.
- `go vet ./...` — clean.
- `bun run typecheck` and `bun run build:web` — pass.
- Live app log at `~/.local/share/mygotion/logs/mygotion.log` showed
  `component=app caller=main.go:112`, `component=storage caller=service.go:108`
  and `component=ui` frontend entries; a grep found no token/password values.
- UI preview (Chromium with a stub bridge) showed the Logs panel, the populated
  path and a level change from info to debug.

## Limits

- Bodies are never logged; HTTP records carry method, redacted URL, status and
  duration only.
- Debug logging includes one record per HTTP request and per changed file; it is
  meant for reproducing an issue, not for daily use.
- Rotation is size-based (10 MiB × 5); logs older than that are discarded.
