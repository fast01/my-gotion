# Quick Task: Structured logging

## Goal

Make debugging a running desktop app possible without reproducing the issue in
a terminal: one structured logger for the Go backend and the webview, written to
a rotating per-user log file, with runtime level control and a settings panel.

## Design

### `internal/logging`

- `Setup(Options{Dir, Console, Format})` installs a `log/slog` default handler
  writing to stderr and `<Dir>/mygotion.log`.
- Rotation: 10 MiB per file, 5 backups (`mygotion.log.1`…`.5`), mutex-guarded,
  no external dependency.
- Format: text (default) or JSON; `AddSource` on; timestamps are RFC3339.
- Level: `MYGOTION_LOG_LEVEL` env > `<Dir>/logging.json` > `info`, with
  `debug|info|warn|error`, stored in a `slog.LevelVar`.
- `SetLevel` updates the level and persists it atomically; `Close` flushes.
- `Component(name)` returns a logger with `component=<name>`.
- `SafeURL` strips userinfo, query and fragment before a URL is logged.
- Env: `MYGOTION_LOG_DIR`, `MYGOTION_LOG_FORMAT`, `MYGOTION_LOG_CONSOLE=0`.

### Wiring

- `main`: resolve `<user data>/mygotion/logs`, set up logging first, log session
  metadata, use slog for fatal startup errors, bind `LogService`.
- `LogService`: `Info`, `SetLevel`, `OpenFolder`, `Write` (frontend entries).
- Storage: workspace open/create/rename/switch/restore, index rebuild, and
  background errors at info/warn; no token or config dumps.
- Sync: pass start/end with pulled/removed/conflict counts and duration,
  retries at warn, HTTP request method/URL/status/duration at debug (warn for
  network/5xx), conflict copies at warn, panic stack on recover.
- Frontend: `src/lib/logger.ts` forwards error/warn/info/debug to `LogService`
  and mirrors to the dev console; `window.error` and `unhandledrejection`
  handlers; React Query cache errors logged; existing `console.error` call
  sites switched to the logger.
- Settings: new Logs section with level selector, file path and "Open logs
  folder".

## Verification

- Logging tests: level filtering, rotation/backup cap, concurrent writes,
  level persistence, invalid level rejection, SafeURL redaction.
- `go test ./...`, `go vet ./...`, `bun run typecheck`, `bun run build:web`.
- Smoke: start the app, trigger a sync error, confirm the line lands in the log
  file and the Settings panel reports the path/level.

## Limits

- Logs live outside the workspace, so they are never synced.
- Debug HTTP logs include URLs only; tokens/passwords are never passed to the
  logger.
