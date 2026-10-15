# Pitfalls Research

**Domain:** Local-first Block Editor & WebDAV Sync Desktop Application (`egoist/mygo`, Scheme 4 Document Store + Pure-Go SQLite, WebDAV)
**Researched:** 2026-10-15
**Confidence:** HIGH

---

## Critical Pitfalls

### Pitfall 1: WebDAV Server Inconsistencies & Protocol Quirks (Nutstore, Nextcloud, Nginx, Synology, InfiniCLOUD)

**What goes wrong:**
WebDAV client implementations that work flawlessly against a local test server fail in production when connecting to real-world cloud providers. Common failures include:
- **Depth: infinity rejection:** Server returns `403 Forbidden` or `501 Not Implemented` when fetching file listings recursively.
- **Trailing slash sensitivity:** Directory operations fail or return HTTP `301 Moved Permanently` / `405 Method Not Allowed` if the URL omits a trailing slash (e.g., Nextcloud requires `/notes/`, not `/notes`). Conversely, `MKCOL` fails on certain servers if a trailing slash is present.
- **Unreliable / Missing ETags:** Apache mod_dav with `mod_deflate` transforms strong ETags into weak ETags (`W/"..."`), or strips them entirely. Nginx WebDAV extensions and Nutstore (坚果云) may generate custom or unstable ETags that change on file access or touch, breaking change detection.
- **Lock timeouts & unsupported locking:** Many personal WebDAV servers (and Nutstore) reject HTTP `LOCK` with `405 Method Not Allowed`, or lock tokens expire unpredictably, leading to deadlocks if the client relies on exclusive locks.
- **Unicode NFC vs NFD Normalization:** macOS clients send NFD (decomposed) filenames, while Linux/Windows servers store NFC (precomposed). Synology DSM and Nextcloud may create duplicate files or fail lookups for filenames containing accented or CJK characters.

**Why it happens:**
RFC 4918 (WebDAV) leaves substantial room for server implementation discretion. Enterprise servers (Nextcloud, Apache) intentionally disable expensive operations like `Depth: infinity` to prevent Denial of Service (DoS) attacks. Developers testing against naive in-memory WebDAV libraries overlook RFC deviations and real-world provider constraints.

**How to avoid:**
1. **Never use `Depth: infinity`:** Implement directory discovery using BFS/DFS with `Depth: 1` exclusively.
2. **Strict URL normalization:** Always append `/` for collections/directories in requests; strip trailing `/` for files. Follow HTTP 301/302 redirects automatically while preserving WebDAV headers and auth credentials.
3. **Compound change detection:** Do not rely solely on ETags. Use a 3-way check: `(ETag, Content-Length, Last-Modified)`. If ETag is weak or missing, fall back to remote `Last-Modified` timestamp and local SHA-256 / byte-length hashing.
4. **Optimistic concurrency without WebDAV locks:** Avoid `LOCK`/`UNLOCK` verbs completely. Standardize on atomic conditional PUTs with `If-Match: <etag>` or timestamp comparisons. If a collision occurs, fall back to creating a conflict copy (`<id>.conflict-<device>.json`).
5. **Unicode NFC normalization:** Enforce Unicode NFC normalization (`golang.org/x/text/unicode/norm`) on all paths, filenames, and remote WebDAV URLs before sending requests.

**Warning signs:**
- `403 Forbidden` on directory tree discovery against Nextcloud or InfiniCLOUD.
- Files re-uploading on every sync cycle despite zero content changes (indicates unstable/weak ETags).
- HTTP redirect loops or `405 Method Not Allowed` on collection paths.
- Chinese/Japanese filenames appearing as broken duplicate files on macOS/Linux.

**Phase to address:**
Phase: WebDAV Sync Engine Core (Early Sync Protocol Implementation).

---

### Pitfall 2: Desktop Webview Cross-Platform Quirks (Linux WebKitGTK vs Windows WebView2 vs macOS WKWebView)

**What goes wrong:**
Code running inside `egoist/mygo` exhibits subtle platform-specific breaks:
- **CORS / Custom URI Scheme blockers:** Loading local image attachments (`assets/img-123.png`) or making RPC calls over `file://` or custom schemas (`app://`) works on Windows WebView2 but fails on macOS WKWebView and Linux WebKitGTK due to strict local resource access restrictions.
- **Clipboard API security exceptions:** `navigator.clipboard.readText()` and `writeText()` throw `SecurityError` or `NotAllowedError` on Linux WebKitGTK (especially under Wayland) because the webview is not considered "user-activated" in the same browser permission context.
- **Context menu hijacking:** Native OS context menus ("Back", "Reload", "Inspect Element") show up over custom Notion-style Slash commands (`/`) or block handle menus.
- **Font rendering & subpixel alignment:** Linux WebKitGTK font metrics differ from Windows DirectWrite and macOS CoreText, causing cursor alignment drifting inside block contenteditable elements.
- **Drag-and-Drop inconsistencies:** HTML5 Drag & Drop (`dataTransfer`) behaves inconsistently across platforms when dragging block nodes or external files into the editor.

**Why it happens:**
`egoist/mygo` binds to the operating system's native Webview (WebKitGTK on Linux, WebView2/Chromium on Windows, WKWebView on macOS) rather than bundling a unified Chromium runtime like Electron. Each engine implements web standards, sandbox security, and OS bridges differently.

**How to avoid:**
1. **Local asset streaming via Go HTTP/Custom Scheme:** Never use raw `file://` URLs for user attachments. Register a custom scheme handler in Go (or an internal localhost server on an ephemeral loopback port) with proper CORS headers (`Access-Control-Allow-Origin: *`) to serve assets securely.
2. **Native clipboard bridge:** Implement Go-side clipboard methods (`mygo.Clipboard.ReadText()`, `mygo.Clipboard.WriteText()`) using native Go OS clipboard libraries (e.g. `golang.design/x/clipboard`), exposing them via RPC to bypass webview permission sandboxes.
3. **Global contextmenu interception:** Intercept `window.addEventListener('contextmenu', e => e.preventDefault())` at the root document, opening custom React-rendered context menus.
4. **Synthetic drag events:** Use well-tested drag abstraction libraries (e.g., `@dnd-kit`) that support pointer events instead of relying purely on native HTML5 `dataTransfer`.

**Warning signs:**
- Images display on Windows development machines but render as broken image icons on Linux or macOS.
- Copy/paste shortcuts (`Ctrl+V` / `Cmd+V`) fail silently or crash on Wayland Linux desktops.
- Right-clicking a block displays Chromium/WebKit native navigation menus instead of Notion block options.

**Phase to address:**
Phase: Desktop Skeleton & Shell Integration (`egoist/mygo` App Bootstrap).

---

### Pitfall 3: Scheme 4 Projection Desynchronization (File SSOT vs SQLite Projection Cache)

**What goes wrong:**
In Scheme 4, single-document JSON files on disk are the Single Source of Truth (SSOT), while a pure-Go SQLite database (`modernc.org/sqlite`) acts as a projection cache for fast Table filtering and FTS5 search. Desynchronization occurs when:
- **Index lag / stale reads:** The user edits a document, the UI immediately queries SQLite for the updated title/tags in a Database Table view, but the background indexing pipeline has not finished parsing and committing the JSON to SQLite.
- **SQLite write contention (`SQLITE_BUSY`):** Pure-Go `modernc.org/sqlite` does not support multi-threaded concurrent writers. If multiple file writes trigger concurrent SQLite transactions, queries fail with `database is locked`.
- **Dangling index records ("Ghost Pages"):** A user deletes or renames `page-xyz.json` on disk (or sync deletes it), but SQLite still contains the row. The page appears in search results and Database views, but clicking it throws `404 Not Found`.
- **Index corruption after crash:** The application crashes or loses power while writing to disk or SQLite, leaving SQLite out of sync with filesystem state.

**Why it happens:**
Dual-write systems without an atomic distributed transaction protocol inevitably drift if writes to the file system and database are decoupled without strict serialization and reconciliation mechanisms.

**How to avoid:**
1. **Single-worker indexing queue:** Route all SQLite index operations through a single Go channel handled by a dedicated indexing goroutine.
2. **SQLite WAL mode & busy timeout:** Initialize SQLite with `PRAGMA journal_mode = WAL; PRAGMA busy_timeout = 5000; PRAGMA synchronous = NORMAL;`.
3. **Atomic file writes:** Write JSON to a temporary file (`.tmp`) in the same directory, then rename atomically (`os.Rename`), ensuring readers never see partial JSON writes.
4. **Generation / Version hashing:** Store `mtime` and `sha256` in both the JSON file header and the SQLite `pages_index` table. Skip indexing if hashes match.
5. **Reconciliation & "Rebuild Index" command:** Provide an idempotent startup scan: read directory filenames, compare `mtime`/hashes against SQLite, delete orphaned SQLite records, and re-index updated files. Expose a user-facing "Rebuild Index" button in Settings that wipes the SQLite database and rebuilds projections from scratch in seconds.

**Warning signs:**
- Database Table view shows outdated property values immediately after closing a page.
- Log entries containing `SQLITE_BUSY` or `database is locked`.
- Deleted pages still showing up in global search.

**Phase to address:**
Phase: Storage Engine & SQLite Projection Pipeline.

---

### Pitfall 4: Block Editor State Loss, IME Glitches & Cursor Position Desynchronization

**What goes wrong:**
Building a custom Notion-like block editor in React often leads to severe typing and cursor issues:
- **Cursor jump to start/end:** Typing a character causes React to re-render the block component; the browser's native DOM reconciliation wipes the current Selection, resetting the caret to position 0 or end of line.
- **CJK IME composition breakage:** When typing Chinese (Pinyin), Japanese, or Korean, React re-renders interrupt the browser's active `CompositionEvent`, causing partial Pinyin to be committed immediately into the document as garbled text.
- **Debounce data loss on navigation/close:** The editor debounces saving to disk (e.g., 500ms). If the user types and immediately clicks another page in the sidebar or closes the window, pending in-memory edits in the debounce buffer are permanently discarded.
- **Block split / merge text destruction:** Pressing Enter in the middle of a block splits it into two blocks; pressing Backspace at position 0 merges with the previous block. If state updates are not synchronized with the DOM Selection API, text gets duplicated or truncated during splits/merges.

**Why it happens:**
Treating rich text contenteditable elements as standard React controlled inputs (`<input value={val} onChange={...} />`) violates how browsers handle `contenteditable`. Browsers maintain their own internal selection and undo/redo stacks that fight with React's Virtual DOM diffing algorithm.

**How to avoid:**
1. **Uncontrolled block boundaries with local DOM management:** Keep block text uncontrolled inside `contenteditable`. Let the browser handle native character insertion and selection. Only update React state on blur or via debounced snapshot synchronization.
2. **IME composition guard:** Track `isComposing` via `compositionstart` and `compositionend`. Suppress all custom keydown actions (Enter to split, Backspace to merge, Slash menu) while `isComposing` is true.
3. **Synchronous flush on unmount and navigation:** Implement a lifecycle hook where `flush()` is called synchronously on `beforeunload`, page navigation, or component unmount, ensuring pending debounce timers write to memory/disk immediately.
4. **Stable Block ID keys:** Assign immutable UUIDs to each block node. Never use array indices as React keys (`key={block.id}`), preventing DOM node recycling from scrambling cursor focus.

**Warning signs:**
- Caret jumps to the start of the block every time a letter is typed.
- Chinese Pinyin input commits English letters prematurely when space or number keys are pressed.
- Rapid typing followed by immediate page switching causes the last few words to vanish.

**Phase to address:**
Phase: Block Editor Core Engine.

---

### Pitfall 5: Asset Sync Queue Starvation & Attachment Bloat

**What goes wrong:**
Users drag images (e.g. 5MB–20MB screenshots or camera photos) into documents. When sync triggers:
- **Document sync lockup:** The sync engine uploads large image files sequentially over WebDAV before syncing text documents. A 1KB markdown/JSON update on page A is delayed by several minutes while 50MB of images are transferring over slow upstream connections.
- **Sync timeout & endless retry:** A network blip during a 20MB image upload causes the entire batch to fail and restart from the beginning, starving all subsequent document sync operations indefinitely.
- **Storage bloat:** Copying or duplicating blocks duplicates images on disk and remote storage.

**Why it happens:**
Treating large binary assets and lightweight document metadata as equal citizens in a single FIFO (First-In, First-Out) sync queue.

**How to avoid:**
1. **Dual-priority sync queues:** Split the sync engine into two independent pipelines:
   - **Priority 1 (High):** Document JSON metadata, page trees, and block structure (small, fast, instant sync).
   - **Priority 2 (Low / Background):** Binary assets (`assets/` directory) with throttled, chunked, or sequential background uploading.
2. **Content-addressable storage (CAS):** Store images using their SHA-256 hash as the filename (`assets/<sha256>.<ext>`). This automatically deduplicates identical images across pages and workspaces.
3. **Lazy asset fetching:** When syncing down from WebDAV on a new device, download document JSON files immediately so pages can be opened instantly. Defer downloading images until they scroll into view, or queue them in the background with local placeholder rendering.

**Warning signs:**
- Editing a document on Laptop takes 5 minutes to appear on Desktop because an image was pasted on another page.
- WebDAV upload errors on large attachments block all text syncing.
- Disk usage doubles when duplicating pages with images.

**Phase to address:**
Phase: Asset Management & Advanced Sync Pipelines.

---

### Pitfall 6: Conflict File Storms & File Watcher Ping-Pong Loops

**What goes wrong:**
A dangerous feedback loop between the local file watcher and the WebDAV sync engine:
1. WebDAV sync downloads `page-1.json` from the server and writes it to the local data directory.
2. The local OS file watcher (`fsnotify`) detects a file modification event on `page-1.json`.
3. The watcher notifies the sync engine: "Local file changed, needs upload!"
4. The sync engine uploads `page-1.json` back to the server, updating the server's ETag and timestamp.
5. The next sync poll detects the new remote timestamp, downloads it again, and the loop repeats infinitely.
- **Conflict file multiplication:** If two devices are online simultaneously, device A creates `page-1.conflict-A.json`. Device B syncs this file, treats it as a newly created local conflict, and creates `page-1.conflict-A.conflict-B.json`, causing hundreds of recursive conflict files to flood the directory.

**Why it happens:**
Failure to distinguish between "file changes caused by local user typing" and "file changes caused by the sync engine writing remote updates to disk", combined with non-terminal conflict file naming logic.

**How to avoid:**
1. **Write suppression tokens / In-flight registry:** Before the sync engine writes any file to disk, record its path and expected modification time/hash in an in-memory `SyncSuppressionSet`. When the file watcher fires, check if the event matches an entry in the suppression set. If so, drop the event.
2. **Terminal conflict naming:** Conflict files must follow a strict, terminal naming convention (e.g. `<id>.conflict-<device-id>-<timestamp>.json`). The sync engine must treat conflict files as read-only snapshots and **never** create a conflict copy of an existing conflict file.
3. **Deterministic tie-breaking:** Compare file hashes before declaring a conflict. If remote and local content hashes are identical, update the local metadata timestamp without writing to disk or creating conflict copies.

**Warning signs:**
- CPU spikes and continuous disk I/O when sync is active.
- Workspace folders suddenly filling with dozens of `.conflict-*.conflict-*.json` files.
- Network traffic monitor shows constant uploading/downloading of unchanged files.

**Phase to address:**
Phase: WebDAV Sync Engine & File Watcher Integration.

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| Storing SQLite as the Single Source of Truth (no JSON files) | Fast queries, simpler single-tier architecture | Syncing a monolithic `.sqlite` file over WebDAV causes database locking, corruption, and massive sync collisions | **Never** — Scheme 4 (JSON files SSOT + SQLite projection) is strictly required |
| Using WebDAV `LOCK`/`UNLOCK` for concurrency | Feels like standard database transactions | Unsupported by many servers (Nutstore, custom Nginx); leaves orphaned locks on crash; network drops break sync | **Never** — Use optimistic concurrency with conflict files |
| Synchronous SQLite index updates on UI thread | Table views immediately reflect changes without async queue | UI freezes during large block edits or bulk imports; `SQLITE_BUSY` crashes | **Only in initial prototype**; replace with async queue before release |
| Native `file://` protocol for image rendering | No need for Go HTTP asset server | Blocked by WKWebView/WebKitGTK CORS security policies on macOS and Linux | **Never** — Use Go custom scheme or loopback HTTP server |
| Relying on array indices as React keys in block tree | Quick to implement block rendering | Cursor jumping, input focus scrambled, and wrong blocks re-rendered on insert/delete | **Never** — Every block must have an immutable UUID |
| Polling WebDAV every 2 seconds for changes | Near-instant sync detection | Triggers WebDAV provider rate-limits (HTTP 429), drains battery, and wastes bandwidth | **Never** — Use adaptive polling (e.g. on window focus, after local edit debounce, and every 60s idle) |
| Monolithic document JSON containing embedded base64 images | Single file per page, easy to serialize | JSON size explodes to tens of megabytes; text edits freeze; sync bandwidth wasted | **Never** — Store images as separate files in `assets/` |

---

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| **Nutstore (坚果云)** | Sending high-frequency concurrent WebDAV requests; using special characters in filenames | Throttle requests to max 2 concurrent connections; sanitize filenames to standard alphanumeric/hyphen/CJK; handle HTTP 429 backoff |
| **Nextcloud** | Omitting trailing slashes on collection URLs; expecting `Depth: infinity` to work | Normalize all folder URLs with trailing `/`; use `Depth: 1` directory traversal exclusively; append `/remote.php/dav/files/<user>/` prefix correctly |
| **Nginx WebDAV** | Assuming `MKCOL`, `PROPFIND`, `DELETE` are enabled by default | Document required nginx modules (`nginx-dav-ext-module`) for self-hosted users; verify HTTP methods during initial connection test |
| **Synology DSM** | UTF-8 NFD filename decomposition from macOS causing duplicate file creation | Run all paths through Unicode NFC normalization before sending WebDAV requests |
| **Linux WebKitGTK** | Assuming `navigator.clipboard` or `window.open` works like Chrome | Bridge clipboard and external URL opening to native Go host methods via RPC |
| **macOS WKWebView** | Loading local disk images via `<img src="file:///...">` | Register a custom scheme (`gotion://assets/...`) or run a local loopback Go HTTP server with CORS |
| **pure-Go SQLite (`modernc.org/sqlite`)** | Opening multiple concurrent connection pools with default settings | Use single-connection writer pool, set `PRAGMA busy_timeout = 5000;`, and enable `WAL` mode |

---

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| **Full Workspace Re-indexing on Startup** | App startup takes 30+ seconds; CPU fans spin at 100% | Compare disk `mtime` and stored `hash` against SQLite; only parse and re-index changed files | > 500 pages |
| **Unbounded In-Memory Block Tree** | Memory usage spikes to several gigabytes; typing lags | Virtualize long document block lists; unmount off-screen block content while preserving structural placeholders | > 1,000 blocks in a single document |
| **Single-File Full JSON Serialization on Keystroke** | High disk I/O; SSD wear; occasional UI frame drops | Debounce serialization (500ms–1000ms); separate in-memory state updates from disk flushing | Rapid typing on large pages (> 50KB JSON) |
| **Full Directory PROPFIND on Every Sync** | WebDAV sync latency increases linearly with page count | Maintain a local sync state cache with remote ETags; only inspect modified directories or query top-level metadata | > 1,000 files in sync folder |
| **Unindexed SQLite Table Filtering** | Filtering database views (e.g., status = "Done") takes hundreds of milliseconds | Add proper secondary indexes in SQLite on frequently queried properties (tags, status, date) | > 5,000 rows in Database Table |

---

## Security Mistakes

| Mistake | Risk | Prevention |
|---------|------|------------|
| **Plaintext WebDAV Password Storage** | Credentials compromised if configuration file is leaked or inspected | Store WebDAV passwords/tokens in system keychain (`keyring` / `SecretService` / `Credential Manager`) via native Go library, not in plain JSON config |
| **Arbitrary File Access via Custom Scheme** | Path traversal vulnerability (e.g. `gotion://assets/../../../../etc/passwd`) | Strictly sanitize and validate requested asset paths; constrain file access to the workspace `assets/` directory |
| **HTML / Markdown Injection in Block Editor** | Cross-Site Scripting (XSS) executing in the webview context with native bridge access | Sanitize all pasted HTML using DOMPurify; treat raw text blocks as plain text or structured AST tokens |
| **Exposing Unrestricted Go RPC Methods** | Malicious script inside webview executing arbitrary system commands | Whitelist exposed Go methods; never expose generic `exec.Command` or unbounded filesystem write APIs to the webview |
| **Ignoring WebDAV TLS/SSL Certificate Errors** | Man-in-the-Middle (MitM) attacks intercepting notes and credentials on public Wi-Fi | Strictly enforce valid TLS certificates by default; allow self-signed certificates only via explicit user opt-in toggle in Settings |

---

## UX Pitfalls

| Pitfall | User Impact | Better Approach |
|---------|-------------|-----------------|
| **Silent Sync Failures** | User assumes notes are safely backed up, but sync has been failing for weeks due to expired password or rate limit | Prominent sync status indicator in bottom/top bar (Green = Synced, Blue = Syncing, Yellow = Offline, Red = Error) with click-to-view error details |
| **Cryptic Conflict Resolution** | User is shown raw JSON diffs or forced to choose between local and remote versions immediately | Automatically preserve both: keep local version active, create a conflict page in sidebar with a clear badge, and offer a visual side-by-side compare tool |
| **Aggressive Autosave Toasts** | Annoying "Saved!" notifications popping up every 5 seconds while typing | Subtle, unobtrusive status text in window title or footer; never use modal or toast alerts for normal saves |
| **Destructive Slash Command (`/`) Triggering** | Typing math formulas (e.g. `1/2`) or URLs triggers the slash menu and steals focus | Only trigger slash menu when `/` is typed at the start of a block or preceded by a whitespace character |
| **Unresponsive UI During Sync** | App freezes or stutters while uploading large files or syncing on slow networks | Run all network, file I/O, and SQLite indexing operations in background Go goroutines; keep frontend UI thread completely non-blocking |

---

## "Looks Done But Isn't" Checklist

- [ ] **WebDAV Sync:** Often works on local Nextcloud Docker — verify against real Nutstore (坚果云) and InfiniCLOUD with latency, rate limits, and special characters.
- [ ] **Trailing Slashes:** Often tested with one URL format — verify that both `https://dav.example.com/notes` and `https://dav.example.com/notes/` resolve correctly without throwing 301/405 errors.
- [ ] **CJK IME Input:** Often tested only with English text — verify Chinese (Pinyin), Japanese, and Korean input inside blocks without dropped keystrokes or cursor jumps.
- [ ] **Window Close Data Integrity:** Often tested by letting debounce timers finish — verify typing a word and immediately pressing `Alt+F4` / `Cmd+Q` does not lose the word.
- [ ] **Offline to Online Transition:** Often tested in always-connected state — verify editing pages offline, reconnecting to Wi-Fi, and confirming clean automatic sync without duplicate conflicts.
- [ ] **Scheme 4 Database Projection:** Often works for newly created pages — verify that deleting a `.json` file from the operating system file manager updates or purges the SQLite Table view accordingly.
- [ ] **Large Image Pasting:** Often tested with 10KB sample images — verify pasting a 15MB 4K screenshot does not freeze the editor or starve text sync.
- [ ] **Cross-Platform Context Menus:** Often tested on macOS — verify Linux WebKitGTK and Windows WebView2 right-click behavior suppresses native browser menus and displays custom app menus.

---

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| **SQLite Projection Desynchronization** | LOW | Run the built-in "Rebuild Index" command: drops the local SQLite database cache, scans the `.json` workspace directory, and regenerates all projection tables and FTS5 indexes in background. |
| **WebDAV Sync In-Flight Loop / Ping-Pong** | MEDIUM | 1. Pause active sync engine.<br>2. Clear in-memory `SyncSuppressionSet` and sync state cache.<br>3. Scan workspace for duplicate `.conflict.*` files and consolidate.<br>4. Fetch remote manifest with `Depth: 1`, reconcile timestamps, and resume sync. |
| **Accidental Overwrite / Bad Merge** | MEDIUM | Restore from local backup or WebDAV conflict copy. If remote file was overwritten, check WebDAV server versioning (e.g., Nextcloud trashbin/versions) or local file snapshot history. |
| **Corrupted Single-Page JSON** | LOW | Because Scheme 4 uses individual JSON files per page, corruption of one file does not affect the rest of the workspace. Parse error isolates the broken page; other pages remain fully accessible. Recover broken page from `.tmp` backup or conflict copy. |
| **WebDAV Authentication Lockout (HTTP 429 / 401)** | LOW | Trigger visual warning icon in UI; pause auto-sync; open Account Settings dialog prompting user to re-enter token or wait for rate-limit cooldown. |

---

## Pitfall-to-Phase Mapping

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| **Desktop Webview Cross-Platform Quirks** | Phase 1: App Skeleton & Native Webview Shell | Automated/manual smoke tests on Linux (WebKitGTK), Windows (WebView2), and macOS (WKWebView) verifying custom schemes, clipboard bridge, and context menus. |
| **Block Editor State Loss & IME Glitches** | Phase 2: Block Editor Engine Core | Rigorous test suite testing CJK Pinyin input, block split/merge at boundary positions, and immediate window close during active debounce. |
| **Scheme 4 Projection Desync & SQLite Locking** | Phase 3: Storage Engine & SQLite Projections | Concurrency test with 100 rapid file modifications and simultaneous Table queries; test "Rebuild Index" command recovers deleted/corrupted index records. |
| **WebDAV Protocol Quirks & Trailing Slashes** | Phase 4: WebDAV Client & Connectivity | Integration test suite connecting to Nextcloud, Nutstore, and Apache WebDAV; test directory listing without `Depth: infinity` and handle 301 redirects. |
| **Conflict File Storms & Watcher Loops** | Phase 5: Incremental Sync Engine & Conflict Resolution | Simulated multi-client sync test triggering concurrent edits on two devices; verify suppression tokens prevent ping-pong loops and conflict files do not multiply recursively. |
| **Asset Sync Starvation & Large File Bloat** | Phase 6: Asset Pipeline & Performance Optimization | End-to-end sync benchmark uploading a 20MB image while concurrently updating and verifying instant delivery of a 2KB text page. |

---

## Sources

- [RFC 4918: HTTP Extensions for WebDAV](https://datatracker.ietf.org/doc/html/rfc4918)
- [Nextcloud WebDAV Implementation & Depth Limitations](https://docs.nextcloud.com/server/latest/developer_manual/client_apis/WebDAV/)
- [WebKitGTK DOM & Clipboard Sandboxing Quirks](https://webkitgtk.org/reference/webkit2gtk/stable/)
- [Microsoft Edge WebView2 Cross-Origin & Local Scheme Handling](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/working-with-local-content)
- [modernc.org/sqlite Concurrency & Locking Guidelines](https://pkg.go.dev/modernc.org/sqlite)
- [ContentEditable & IME Composition Challenges (W3C Editing Explainer)](https://w3c.github.io/editing/docs/contentEditable/)
- [Notion Architecture: Data Model and Block Tree Evolution](https://www.notion.so/blog/data-model-behind-notion)
- [Logseq & Obsidian Community Post-Mortems on Cloud Storage & WebDAV Sync Loops](https://discuss.logseq.com/)

---
*Pitfalls research for: MyGotion (Local-First Notion Clone with Scheme 4 & WebDAV)*
*Researched: 2026-10-15*
