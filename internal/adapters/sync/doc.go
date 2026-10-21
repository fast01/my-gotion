// Package sync keeps the JSON files under the workspace root (pages/,
// databases/, assets/) in step with a remote backend: a WebDAV folder or a
// GitHub repository. The files are the source of truth; the SQLite index is
// rebuilt by the owner whenever a sync pulled pages or databases.
//
// # State
//
// <root>/sync_meta.json records, per file, what local disk and the server last
// agreed on: content hash, local mtime and size, and the server's ETag, mtime
// and size. It also records which server it describes and when the last sync
// succeeded. It is written atomically and loaded at startup, so conflict
// detection survives restarts. State recorded against a different server or
// folder is discarded, and a missing or unreadable file only means the next
// sync compares file contents instead of trusting history.
//
// # Reconciliation
//
// Each file is compared three ways: local file, server file, recorded state. A
// side has changed when it no longer matches the record (local by content hash,
// server by ETag, falling back to size and mtime). A change on one side is
// copied to the other. When both sides look changed, the contents decide:
// identical files are simply recorded, a server file that still holds the last
// synced content means only its metadata moved, and anything else is a
// conflict. A conflict keeps the local file as <name>.conflict-<device>-<ts>.json
// next to the original, takes the server version as the main file, and reports
// the copy through the conflict callback. Conflict copies are never synced.
// Without a record both sides count as changed, so differing files are never
// silently overwritten.
//
// Content-addressed assets are never re-read while their stat is unchanged.
//
// A file that was in sync and is now missing on one side was deleted there, so
// the deletion is propagated to the other side. It is never destroyed: the
// local copy moves to <root>/.sync-trash/<dir>/ and the server copy moves
// into <remote>/.trash/<dir>/, both kept for trashRetention. An edit wins over
// a delete, and a pass that would delete more than massDeleteFloor files and
// more than half of everything in sync is treated as an accident: its deletions
// are not propagated and the surviving copies are restored instead.
//
// # Scheduling
//
// SyncNow runs one sync and retries transient remote failures (transport
// errors, 408/425/429/5xx) after 1s, 2s and 4s. Start syncs at startup and then
// every minute; TriggerDebouncedSync syncs 3 seconds after the last local
// write. Close aborts a sync in flight, including its retry pauses.
package sync
