package sync

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"my-gotion/internal/domain"
)

// recorder captures the callbacks an engine fires.
type recorder struct {
	mu        sync.Mutex
	conflicts []string
	pulled    [][]string
	statuses  []domain.SyncStatus
}

func record(e *SyncEngine) *recorder {
	r := &recorder{}
	e.SetConflictCallback(func(name string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.conflicts = append(r.conflicts, name)
	})
	e.SetPulledCallback(func(changed []string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.pulled = append(r.pulled, changed)
	})
	e.SetStatusCallback(func(s domain.SyncStatus) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.statuses = append(r.statuses, s)
	})
	return r
}

func (r *recorder) conflictNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.conflicts)
}

func (r *recorder) pullCalls() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.pulled)
}

// connecting is the status every sync attempt starts with, so counting it
// counts attempts without depending on how many HTTP requests one attempt takes.
const connecting = "Connecting to WebDAV..."

func (r *recorder) statusCount(message string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, s := range r.statuses {
		if s.Message == message {
			n++
		}
	}
	return n
}

func mustSync(t *testing.T, e *SyncEngine) {
	t.Helper()
	if err := e.SyncNow(); err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
}

func expectRequests(t *testing.T, dav *davServer, put, get int) {
	t.Helper()
	if n := dav.count("PUT "); n != put {
		t.Errorf("expected %d PUT requests, got %d", put, n)
	}
	if n := dav.count("GET "); n != get {
		t.Errorf("expected %d GET requests, got %d", get, n)
	}
}

func TestUploadsLocalOnlyFileAndRecordsState(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, `{"v":1}`)
	mustSync(t, e)

	if got := dav.read(rel); got != `{"v":1}` {
		t.Fatalf("server content = %q", got)
	}
	meta := loadSyncMeta(ws.path(metaFileName))
	fm, ok := meta.Files[rel]
	if !ok {
		t.Fatalf("sync_meta.json has no entry for %s: %+v", rel, meta.Files)
	}
	if fm.Hash != ComputeHash([]byte(`{"v":1}`)) || fm.Size != 7 || fm.ModTime == 0 {
		t.Errorf("local half of the base is wrong: %+v", fm)
	}
	if fm.RemoteETag == "" || fm.RemoteSize != 7 || fm.RemoteModTime == 0 {
		t.Errorf("remote half of the base is wrong: %+v", fm)
	}
	if meta.LastSyncTime == 0 || meta.Remote == "" {
		t.Errorf("sync_meta.json lacks lastSyncTime/remote: %+v", meta)
	}
	if st := e.GetStatus(); st.State != domain.StateSynced || st.LastSyncTime != meta.LastSyncTime {
		t.Errorf("status = %+v, want synced at %d", st, meta.LastSyncTime)
	}

	// Nothing changed: the second run must only look, not transfer.
	dav.reset()
	mustSync(t, e)
	expectRequests(t, dav, 0, 0)
	if n := dav.count("MKCOL "); n != 0 {
		t.Errorf("folders that exist must not be created again, got %d MKCOL requests", n)
	}
}

func TestDownloadsRemoteOnlyFile(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rec := record(e)
	rel := "pages/" + pageA + ".json"

	dav.write(rel, `{"from":"other device"}`)
	mustSync(t, e)

	if got := ws.read(rel); got != `{"from":"other device"}` {
		t.Fatalf("local content = %q", got)
	}
	if calls := rec.pullCalls(); len(calls) != 1 || !slices.Equal(calls[0], []string{rel}) {
		t.Errorf("pulled callback calls = %v, want one call with [%s]", calls, rel)
	}
	if len(ws.conflicts("pages")) != 0 {
		t.Errorf("a plain download must not create conflicts")
	}

	dav.reset()
	mustSync(t, e)
	expectRequests(t, dav, 0, 0)
	if calls := rec.pullCalls(); len(calls) != 1 {
		t.Errorf("an idle run must not fire the pulled callback again: %v", calls)
	}
}

func TestSyncsSyncedBlockDocuments(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rec := record(e)
	rel := "synced/" + pageA + ".json"
	content := `{"id":"` + pageA + `","blocks":{"type":"doc","content":[]},"updatedAt":1}`

	// A canonical document created locally is uploaded like any page file.
	ws.write(rel, content)
	mustSync(t, e)
	if got := dav.read(rel); got != content {
		t.Fatalf("server content = %q", got)
	}
	if calls := rec.pullCalls(); len(calls) != 0 {
		t.Errorf("a local edit is not a pull: %v", calls)
	}

	// A document another device wrote is downloaded and announced: open
	// instances of the block must reload their canonical content.
	remoteRel := "synced/" + pageB + ".json"
	remoteContent := `{"id":"` + pageB + `","blocks":{"type":"doc","content":[]},"updatedAt":2}`
	dav.write(remoteRel, remoteContent)
	mustSync(t, e)
	if got := ws.read(remoteRel); got != remoteContent {
		t.Fatalf("local content = %q", got)
	}
	if calls := rec.pullCalls(); len(calls) != 1 || !slices.Equal(calls[0], []string{remoteRel}) {
		t.Errorf("pulled callback calls = %v, want one call with [%s]", calls, remoteRel)
	}

	// Conflict copies stay local, like the other document folders.
	ws.write("synced/"+pageA+".conflict-laptop-1.json", content)
	dav.reset()
	mustSync(t, e)
	expectRequests(t, dav, 0, 0)
	if dav.exists("synced/" + pageA + ".conflict-laptop-1.json") {
		t.Error("a conflict copy must not be synced")
	}
}

func TestEditsOnOneSideAreCopiedToTheOther(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rec := record(e)
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)

	ws.write(rel, "v2 from this device")
	mustSync(t, e)
	if got := dav.read(rel); got != "v2 from this device" {
		t.Fatalf("local edit was not uploaded: %q", got)
	}

	dav.write(rel, "v3 from the other device")
	mustSync(t, e)
	if got := ws.read(rel); got != "v3 from the other device" {
		t.Fatalf("remote edit was not downloaded: %q", got)
	}
	if len(ws.conflicts("pages")) != 0 || len(rec.conflictNames()) != 0 {
		t.Errorf("one-sided edits must not conflict")
	}
}

func TestBothChangedKeepsLocalAsConflictCopy(t *testing.T) {
	for _, folder := range []struct{ dir, id string }{{"pages", pageA}, {"databases", dbA}} {
		t.Run(folder.dir, func(t *testing.T) {
			dav := newDAVServer(t)
			ws := newWorkspace(t)
			e := ws.engine(dav.url())
			rel := folder.dir + "/" + folder.id + ".json"

			ws.write(rel, "v1")
			mustSync(t, e)

			rec := record(e)
			ws.write(rel, "edited on this device")
			dav.write(rel, "edited on the other device")
			mustSync(t, e)

			if got := ws.read(rel); got != "edited on the other device" {
				t.Errorf("the server version must win the main file, got %q", got)
			}
			copies := ws.conflicts(folder.dir)
			if len(copies) != 1 {
				t.Fatalf("expected exactly one conflict copy, got %v", copies)
			}
			want := regexp.MustCompile(`^` + folder.id + `\.conflict-testdev-\d+\.json$`)
			if !want.MatchString(copies[0]) {
				t.Errorf("conflict copy name %q does not match %s", copies[0], want)
			}
			if got := ws.read(folder.dir + "/" + copies[0]); got != "edited on this device" {
				t.Errorf("conflict copy must hold the local edit, got %q", got)
			}
			if got := rec.conflictNames(); !slices.Equal(got, copies) {
				t.Errorf("conflict callback got %v, want %v", got, copies)
			}
			if got := dav.read(rel); got != "edited on the other device" {
				t.Errorf("a conflict must not touch the server, got %q", got)
			}
			if dav.exists(folder.dir + "/" + copies[0]) {
				t.Errorf("conflict copies are local-only but %s reached the server", copies[0])
			}

			// The conflict is settled: nothing moves and nothing new conflicts.
			dav.reset()
			mustSync(t, e)
			expectRequests(t, dav, 0, 0)
			if got := ws.conflicts(folder.dir); !slices.Equal(got, copies) {
				t.Errorf("a settled conflict must not multiply copies: %v", got)
			}
		})
	}
}

// Before sync_meta.json, a restart zeroed the in-memory last-sync time, so
// whichever side had the newer mtime silently overwrote the other.
func TestConflictIsDetectedAcrossRestart(t *testing.T) {
	for _, tc := range []struct {
		name     string
		remoteAt func() time.Time
	}{
		{"remote edit newer than local edit", func() time.Time { return time.Now().Add(time.Hour) }},
		{"remote edit older than local edit", func() time.Time { return time.Now().Add(-time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dav := newDAVServer(t)
			ws := newWorkspace(t)
			first := ws.engine(dav.url())
			rel := "pages/" + pageA + ".json"

			ws.write(rel, "v1")
			mustSync(t, first)
			synced := first.GetStatus().LastSyncTime
			first.Close()

			// Offline: the user edits locally while another device edits the server.
			ws.write(rel, "offline local edit")
			dav.writeAt(rel, "other device edit", tc.remoteAt())

			second := ws.engine(dav.url())
			if got := second.GetStatus().LastSyncTime; got != synced {
				t.Errorf("last sync time after restart = %d, want the persisted %d", got, synced)
			}
			rec := record(second)
			mustSync(t, second)

			if got := ws.read(rel); got != "other device edit" {
				t.Errorf("main file = %q, want the server version", got)
			}
			copies := ws.conflicts("pages")
			if len(copies) != 1 || ws.read("pages/"+copies[0]) != "offline local edit" {
				t.Fatalf("the offline edit must survive as a conflict copy, got %v", copies)
			}
			if !slices.Equal(rec.conflictNames(), copies) {
				t.Errorf("conflict callback got %v, want %v", rec.conflictNames(), copies)
			}
		})
	}
}

func TestOneSidedEditsAreNotConflictsAfterRestart(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	first := ws.engine(dav.url())
	local, remote := "pages/"+pageA+".json", "pages/"+pageB+".json"

	ws.write(local, "a1")
	ws.write(remote, "b1")
	mustSync(t, first)
	first.Close()

	ws.write(local, "a2 offline")
	dav.write(remote, "b2 from other device")

	second := ws.engine(dav.url())
	mustSync(t, second)

	if dav.read(local) != "a2 offline" || ws.read(remote) != "b2 from other device" {
		t.Errorf("one-sided edits must flow to the other side")
	}
	if len(ws.conflicts("pages")) != 0 {
		t.Errorf("unexpected conflicts: %v", ws.conflicts("pages"))
	}
}

func TestFirstSyncNeverOverwritesDifferingFiles(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rec := record(e)
	differs, same := "pages/"+pageA+".json", "pages/"+pageB+".json"

	ws.write(differs, "local version")
	dav.write(differs, "server version")
	ws.write(same, "identical")
	dav.write(same, "identical")
	mustSync(t, e)

	if got := ws.read(differs); got != "server version" {
		t.Errorf("main file = %q", got)
	}
	copies := ws.conflicts("pages")
	if len(copies) != 1 || !strings.HasPrefix(copies[0], pageA+".conflict-") || ws.read("pages/"+copies[0]) != "local version" {
		t.Fatalf("the differing file must leave a conflict copy of the local version, got %v", copies)
	}
	if !slices.Equal(rec.conflictNames(), copies) {
		t.Errorf("conflict callback got %v", rec.conflictNames())
	}
	if ws.read(same) != "identical" || dav.read(same) != "identical" {
		t.Errorf("identical files must stay as they are")
	}
	if n := dav.count("PUT "); n != 0 {
		t.Errorf("a first sync that only reconciles must not upload, got %d PUTs", n)
	}
}

// A server that merely touches a file (new ETag, same bytes) is not an edit,
// and neither side should be treated as changed for it.
func TestMetadataOnlyChangesAreNotEdits(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rec := record(e)
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)

	// Server touched: new ETag, same bytes. Local untouched.
	dav.write(rel, "v1")
	before, _ := os.Stat(ws.path(rel))
	mustSync(t, e)
	after, _ := os.Stat(ws.path(rel))
	if !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("a touch on the server must not rewrite the local file")
	}
	if len(rec.pullCalls()) != 0 {
		t.Errorf("a touch on the server is not a pull: %v", rec.pullCalls())
	}

	// Server touched again, and the local file edited meanwhile: the edit is a
	// plain local change, not a conflict.
	dav.write(rel, "v1")
	ws.write(rel, "v2 local")
	mustSync(t, e)
	if got := dav.read(rel); got != "v2 local" {
		t.Errorf("local edit was not uploaded: %q", got)
	}
	if len(ws.conflicts("pages")) != 0 {
		t.Errorf("unexpected conflicts: %v", ws.conflicts("pages"))
	}

	// Local touched (new mtime, same bytes): nothing to transfer.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(ws.path(rel), later, later); err != nil {
		t.Fatal(err)
	}
	dav.reset()
	mustSync(t, e)
	expectRequests(t, dav, 0, 0)
}

func TestBothSidesMadeTheSameEditIsNotAConflict(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)
	ws.write(rel, "same edit")
	dav.write(rel, "same edit")
	dav.reset()
	mustSync(t, e)

	if len(ws.conflicts("pages")) != 0 {
		t.Errorf("identical edits must not conflict")
	}
	expectRequests(t, dav, 0, 1) // one GET to compare, no upload
}

// Switching to another server (or folder) invalidates the recorded history: it
// described a different remote, so a file that differs there is a conflict, not
// an update to apply.
func TestSwitchingServerDropsRecordedState(t *testing.T) {
	first, second := newDAVServer(t), newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(first.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)
	if loadSyncMeta(ws.path(metaFileName)).Files[rel].Hash == "" {
		t.Fatal("expected a recorded base after the first sync")
	}

	second.write(rel, "unrelated server copy")
	e2 := ws.engine(second.url())
	mustSync(t, e2)

	copies := ws.conflicts("pages")
	if len(copies) != 1 || ws.read("pages/"+copies[0]) != "v1" {
		t.Fatalf("the local file must be preserved when the server changes, got %v", copies)
	}
	if got := ws.read(rel); got != "unrelated server copy" {
		t.Errorf("main file = %q", got)
	}
}

// If another device writes between the listing and our upload, the upload must
// notice instead of clobbering it.
func TestUploadDoesNotClobberAWriteThatRacedTheListing(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)

	ws.write(rel, "local edit")
	var once sync.Once
	dav.setBefore(func(r *http.Request) {
		// The engine's last-look stat of this file: the other device wins the race here.
		if r.Method == "PROPFIND" && r.Header.Get("Depth") == "0" && strings.HasSuffix(r.URL.Path, pageA+".json") {
			once.Do(func() { dav.write(rel, "raced remote edit") })
		}
	})
	mustSync(t, e)

	if got := dav.read(rel); got != "raced remote edit" {
		t.Errorf("the raced remote edit was overwritten: %q", got)
	}
	copies := ws.conflicts("pages")
	if len(copies) != 1 || ws.read("pages/"+copies[0]) != "local edit" {
		t.Errorf("the local edit must be kept as a conflict copy, got %v", copies)
	}
}

// A local edit made while a download is in flight must not be overwritten.
func TestDownloadKeepsAnEditMadeDuringTheTransfer(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	mustSync(t, e)

	dav.write(rel, "remote v2")
	var once sync.Once
	dav.setBefore(func(r *http.Request) {
		if r.Method == "GET" && strings.HasSuffix(r.URL.Path, pageA+".json") {
			once.Do(func() { ws.write(rel, "edit during download") })
		}
	})
	mustSync(t, e)

	if got := ws.read(rel); got != "remote v2" {
		t.Errorf("main file = %q, want the server version", got)
	}
	copies := ws.conflicts("pages")
	if len(copies) != 1 || ws.read("pages/"+copies[0]) != "edit during download" {
		t.Errorf("the in-flight edit must be kept as a conflict copy, got %v", copies)
	}
}

func TestAssetsAreNotRescannedWhenUnchanged(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rec := record(e)
	asset := "assets/0123456789abcdef.png"

	ws.write(asset, "png bytes")
	mustSync(t, e)
	if dav.read(asset) != "png bytes" {
		t.Fatalf("asset was not uploaded")
	}

	// With an unchanged stat the engine must not even open the file.
	if os.Geteuid() != 0 {
		if err := os.Chmod(ws.path(asset), 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(ws.path(asset), 0o644)
	}
	dav.reset()
	mustSync(t, e)
	expectRequests(t, dav, 0, 0)

	// A remote-only asset is fetched, and does not ask for an index rebuild.
	dav.write("assets/fedcba9876543210.png", "other bytes")
	mustSync(t, e)
	if ws.read("assets/fedcba9876543210.png") != "other bytes" {
		t.Errorf("remote asset was not downloaded")
	}
	if calls := rec.pullCalls(); len(calls) != 0 {
		t.Errorf("assets alone must not trigger the pulled callback: %v", calls)
	}
}

func TestContentAddressedAssetsAreAdoptedBySize(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	same, differ := "assets/aaaa.png", "assets/bbbb.png"

	ws.write(same, "12345")
	dav.write(same, "12345")
	ws.write(differ, "local-long-bytes")
	dav.write(differ, "short")
	mustSync(t, e)

	expectRequests(t, dav, 0, 1) // only the differing asset is downloaded
	if got := ws.conflicts("assets"); len(got) != 1 || !strings.HasPrefix(got[0], "bbbb.conflict-") || !strings.HasSuffix(got[0], ".png") {
		t.Errorf("a size mismatch must keep the local asset as a conflict copy, got %v", got)
	}
	if ws.read(differ) != "short" {
		t.Errorf("main asset = %q", ws.read(differ))
	}
}

func TestSkipsFilesThatAreNotPartOfTheSyncSet(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())

	ws.write("pages/"+pageA+".json", "page")
	ws.write("pages/"+pageA+".conflict-old-1.json", "old conflict")
	ws.write("pages/"+pageB+".tmp", "half written")
	ws.write("assets/asset-123.tmp", "half written")
	ws.write("assets/.hidden", "hidden")
	ws.write("assets/real.png", "png")
	mustSync(t, e)

	for _, rel := range []string{"pages/" + pageA + ".conflict-old-1.json", "pages/" + pageB + ".tmp", "assets/asset-123.tmp", "assets/.hidden"} {
		if dav.exists(rel) {
			t.Errorf("%s must not be synced", rel)
		}
	}
	if !dav.exists("pages/"+pageA+".json") || !dav.exists("assets/real.png") {
		t.Errorf("regular files must be synced")
	}
	if dav.exists(metaFileName) || dav.exists("sync_config.json") {
		t.Errorf("sync bookkeeping must never be synced")
	}
}

func TestOneBrokenFileDoesNotStopTheOthers(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())

	ws.write("pages/"+pageA+".json", "refused")
	ws.write("pages/"+pageB+".json", "fine")
	dav.setStatus(func(r *http.Request) int {
		if r.Method == "PUT" && strings.HasSuffix(r.URL.Path, pageA+".json") {
			return http.StatusForbidden
		}
		return 0
	})

	err := e.SyncNow()
	if err == nil || !strings.Contains(err.Error(), pageA) {
		t.Fatalf("expected an error naming the refused file, got %v", err)
	}
	if st := e.GetStatus(); st.State != domain.StateError {
		t.Errorf("status = %+v, want error", st)
	}
	if !dav.exists("pages/" + pageB + ".json") {
		t.Errorf("the healthy file must still be uploaded")
	}
	if loadSyncMeta(ws.path(metaFileName)).Files["pages/"+pageB+".json"].Hash == "" {
		t.Errorf("progress on the healthy file must be recorded")
	}
}

func TestLocalDeleteIsPropagatedToServerTrash(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "a")
	mustSync(t, e)

	if err := os.Remove(ws.path(rel)); err != nil {
		t.Fatal(err)
	}
	mustSync(t, e)

	if dav.exists(rel) {
		t.Errorf("a locally deleted file must be deleted on the server")
	}
	trashed, err := os.ReadDir(dav.path(filepath.Join(remoteTrashDir, "pages")))
	if err != nil || len(trashed) != 1 {
		t.Errorf("the propagated delete must be recoverable from the server trash: %v %v", trashed, err)
	}
	if _, ok := loadSyncMeta(ws.path(metaFileName)).Files[rel]; ok {
		t.Errorf("the state of a deleted file must be forgotten")
	}
}

func TestRemoteDeleteIsPropagatedToLocalTrash(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "a")
	mustSync(t, e)

	if err := os.Remove(dav.path(rel)); err != nil {
		t.Fatal(err)
	}
	rec := record(e)
	mustSync(t, e)

	if ws.exists(rel) {
		t.Errorf("a file deleted on the server must be deleted locally")
	}
	if names, err := os.ReadDir(ws.path(localTrashDir + "/pages")); err != nil || len(names) != 1 {
		t.Errorf("the propagated delete must be recoverable from the local trash: %v %v", names, err)
	}
	if got := rec.pullCalls(); len(got) != 1 || len(got[0]) != 1 || got[0][0] != rel {
		t.Errorf("a propagated delete must reach the index rebuild, got %v", got)
	}
}

func TestEditWinsOverDelete(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "a")
	mustSync(t, e)

	// The server deletes the file; meanwhile it was edited here.
	if err := os.Remove(dav.path(rel)); err != nil {
		t.Fatal(err)
	}
	ws.write(rel, "edited locally")
	mustSync(t, e)

	if !ws.exists(rel) {
		t.Fatalf("an edited file must not be deleted")
	}
	if got := dav.read(rel); got != "edited locally" {
		t.Errorf("the edit must be restored to the server, got %q", got)
	}
}

func TestMassDeletionIsHeldBack(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())

	// More files than the breaker tolerates, all in sync.
	var rels []string
	for i := range massDeleteFloor + 2 {
		rel := "pages/" + formatID(i) + ".json"
		rels = append(rels, rel)
		ws.write(rel, "content")
	}
	mustSync(t, e)

	// A wiped or restored-from-backup server: every file vanishes at once.
	for _, rel := range rels {
		if err := os.Remove(dav.path(rel)); err != nil {
			t.Fatal(err)
		}
	}
	mustSync(t, e)

	for _, rel := range rels {
		if !ws.exists(rel) {
			t.Fatalf("%s was deleted locally by a mass deletion; surviving copies must be restored instead", rel)
		}
		if got := dav.read(rel); got != "content" {
			t.Fatalf("%s was not restored to the server", rel)
		}
	}
}

// formatID makes a stable UUID-shaped name for the i-th test page.
func formatID(i int) string {
	s := fmt.Sprintf("%08x-aaaa-4aaa-8aaa-%012x", i, i)
	return s
}

func TestSyncMetaSurvivesCorruption(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	rel := "pages/" + pageA + ".json"

	ws.write(rel, "v1")
	dav.write(rel, "v1")
	ws.write(metaFileName, "{not json")

	e := ws.engine(dav.url())
	mustSync(t, e)

	if len(ws.conflicts("pages")) != 0 {
		t.Errorf("identical files must not conflict after losing the state")
	}
	if loadSyncMeta(ws.path(metaFileName)).Files[rel].Hash == "" {
		t.Errorf("state must be rebuilt")
	}
}

func TestDisabledSyncTouchesNothing(t *testing.T) {
	dav := newDAVServer(t)
	ws := newWorkspace(t)
	e := ws.engine(dav.url())
	if err := e.configStore.Save(domain.SyncConfig{URL: dav.url(), Enabled: false}); err != nil {
		t.Fatal(err)
	}
	ws.write("pages/"+pageA+".json", "v1")

	mustSync(t, e)
	if n := dav.total(); n != 0 {
		t.Errorf("disabled sync made %d requests", n)
	}
	if st := e.GetStatus(); st.State != domain.StateSynced || st.Message != "Idle" {
		t.Errorf("status = %+v", st)
	}
}

func TestInvalidURLIsReportedWithoutRetrying(t *testing.T) {
	ws := newWorkspace(t)
	e := ws.engine("ftp://example.invalid/dav")
	e.retryDelays = []time.Duration{time.Hour}

	start := time.Now()
	err := e.SyncNow()
	if err == nil || !strings.Contains(err.Error(), "invalid webdav url") {
		t.Fatalf("expected an invalid url error, got %v", err)
	}
	if time.Since(start) > time.Minute || e.GetStatus().State != domain.StateError {
		t.Errorf("an invalid url is permanent: it must fail fast with an error status, got %+v", e.GetStatus())
	}
}
