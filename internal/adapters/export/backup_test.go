package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"my-gotion/internal/domain"
)

func writeBackupFixture(t *testing.T) (string, domain.PageDoc, domain.DatabaseDoc, domain.SyncedBlockDoc, string, string) {
	t.Helper()
	baseDir := t.TempDir()
	for _, dir := range []string{"pages", "databases", "synced", "assets"} {
		if err := os.MkdirAll(filepath.Join(baseDir, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	page := domain.PageDoc{
		ID:        uuid.NewString(),
		Title:     "Backed up",
		CreatedAt: 100,
		UpdatedAt: 200,
		Blocks:    docJSON(t, paragraph(textNode("body"))),
	}
	pageData, _ := json.Marshal(page)
	if err := os.WriteFile(filepath.Join(baseDir, "pages", page.ID+".json"), pageData, 0o644); err != nil {
		t.Fatal(err)
	}

	database := domain.DatabaseDoc{ID: uuid.NewString(), Title: "DB", CreatedAt: 1, UpdatedAt: 2}
	databaseData, _ := json.Marshal(database)
	if err := os.WriteFile(filepath.Join(baseDir, "databases", database.ID+".json"), databaseData, 0o644); err != nil {
		t.Fatal(err)
	}

	synced := domain.SyncedBlockDoc{ID: uuid.NewString(), Blocks: docJSON(t, paragraph(textNode("shared"))), UpdatedAt: 3}
	syncedData, _ := json.Marshal(synced)
	if err := os.WriteFile(filepath.Join(baseDir, "synced", synced.ID+".json"), syncedData, 0o644); err != nil {
		t.Fatal(err)
	}

	asset := strings.Repeat("78", 32) + ".png"
	if err := os.WriteFile(filepath.Join(baseDir, "assets", asset), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}

	for name, content := range map[string]string{
		"cache.db":         "cache",
		"cache.db-wal":     "wal",
		"sync_meta.json":   `{"files":{}}`,
		"sync_config.json": `{"url":"https://dav.example","enabled":true}`,
	} {
		if err := os.WriteFile(filepath.Join(baseDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(baseDir, ".sync-trash"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, ".sync-trash", "junk.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	conflict := filepath.Join(baseDir, "pages", page.ID+".conflict-laptop-1.json")
	if err := os.WriteFile(conflict, pageData, 0o644); err != nil {
		t.Fatal(err)
	}

	return baseDir, page, database, synced, asset, conflict
}

func TestCreateBackupIncludesOnlyPortableData(t *testing.T) {
	baseDir, _, _, synced, asset, _ := writeBackupFixture(t)

	var buffer bytes.Buffer
	if err := CreateBackup(&buffer, BackupOptions{BaseDir: baseDir}); err != nil {
		t.Fatal(err)
	}
	files := mustReadZip(t, buffer.Bytes())

	for _, name := range []string{"sync_config.json", "assets/" + asset, "synced/" + synced.ID + ".json"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("backup is missing %s; entries: %v", name, keysOf(files))
		}
	}
	for name := range files {
		if strings.Contains(name, "cache.db") || name == "sync_meta.json" || strings.Contains(name, ".sync-trash") || strings.Contains(name, ".conflict-") {
			t.Fatalf("backup must exclude device-local state, got %s", name)
		}
	}
}

func TestRestoreWorkspaceRoundTrip(t *testing.T) {
	sourceDir, page, database, synced, asset, _ := writeBackupFixture(t)
	archivePath := filepath.Join(t.TempDir(), "backup.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateBackup(file, BackupOptions{BaseDir: sourceDir}); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	destDir := t.TempDir()
	staleID := uuid.NewString()
	if err := os.MkdirAll(filepath.Join(destDir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destDir, "pages", staleID+".json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(destDir, "synced"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destDir, "synced", staleID+".json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RestoreWorkspace(context.Background(), destDir, archivePath, nil); err != nil {
		t.Fatal(err)
	}

	restored, err := os.ReadFile(filepath.Join(destDir, "pages", page.ID+".json"))
	if err != nil {
		t.Fatalf("restored page missing: %v", err)
	}
	var restoredPage domain.PageDoc
	if err := json.Unmarshal(restored, &restoredPage); err != nil {
		t.Fatal(err)
	}
	if restoredPage.Title != page.Title || restoredPage.ID != page.ID {
		t.Fatalf("restored page = %+v", restoredPage)
	}
	if _, err := os.Stat(filepath.Join(destDir, "pages", staleID+".json")); !os.IsNotExist(err) {
		t.Fatal("restore must remove data that is not in the archive")
	}
	if _, err := os.Stat(filepath.Join(destDir, "databases", database.ID+".json")); err != nil {
		t.Fatalf("restored database missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destDir, "assets", asset)); err != nil {
		t.Fatalf("restored asset missing: %v", err)
	}
	restoredSynced, err := os.ReadFile(filepath.Join(destDir, "synced", synced.ID+".json"))
	if err != nil {
		t.Fatalf("restored synced block missing: %v", err)
	}
	var restoredSyncedDoc domain.SyncedBlockDoc
	if err := json.Unmarshal(restoredSynced, &restoredSyncedDoc); err != nil {
		t.Fatal(err)
	}
	if restoredSyncedDoc.ID != synced.ID {
		t.Fatalf("restored synced block = %+v", restoredSyncedDoc)
	}
	if _, err := os.Stat(filepath.Join(destDir, "synced", staleID+".json")); !os.IsNotExist(err) {
		t.Fatal("restore must replace the synced folder")
	}
	config, err := os.ReadFile(filepath.Join(destDir, "sync_config.json"))
	if err != nil || !strings.Contains(string(config), "dav.example") {
		t.Fatalf("restored sync config missing: %v %s", err, config)
	}
}

func TestRestoreWorkspaceRejectsTraversalAndInvalidDocuments(t *testing.T) {
	validPage := domain.PageDoc{ID: uuid.NewString(), Title: "ok"}
	validPageJSON, _ := json.Marshal(validPage)
	validSynced := domain.SyncedBlockDoc{ID: uuid.NewString(), Blocks: json.RawMessage(`{"type":"doc","content":[]}`)}
	validSyncedJSON, _ := json.Marshal(validSynced)

	cases := []struct {
		name    string
		entries []zipEntrySpec
	}{
		{
			name:    "parent traversal",
			entries: []zipEntrySpec{{Name: "../escape.txt", Content: "owned"}},
		},
		{
			name:    "nested traversal",
			entries: []zipEntrySpec{{Name: "pages/../../escape.json", Content: string(validPageJSON)}},
		},
		{
			name:    "dot segment inside pages",
			entries: []zipEntrySpec{{Name: "pages/../pages/" + validPage.ID + ".json", Content: string(validPageJSON)}},
		},
		{
			name:    "absolute path",
			entries: []zipEntrySpec{{Name: "/tmp/escape.json", Content: string(validPageJSON)}},
		},
		{
			name:    "backslash",
			entries: []zipEntrySpec{{Name: `pages\escape.json`, Content: string(validPageJSON)}},
		},
		{
			name:    "non-uuid document",
			entries: []zipEntrySpec{{Name: "pages/not-a-uuid.json", Content: string(validPageJSON)}},
		},
		{
			name:    "malformed document",
			entries: []zipEntrySpec{{Name: "pages/" + uuid.NewString() + ".json", Content: "not json"}},
		},
		{
			name:    "id mismatch",
			entries: []zipEntrySpec{{Name: "pages/" + uuid.NewString() + ".json", Content: string(validPageJSON)}},
		},
		{
			name:    "synced id mismatch",
			entries: []zipEntrySpec{{Name: "synced/" + uuid.NewString() + ".json", Content: string(validSyncedJSON)}},
		},
		{
			name:    "unknown top level",
			entries: []zipEntrySpec{{Name: "secrets.txt", Content: "x"}},
		},
		{
			name:    "symlink",
			entries: []zipEntrySpec{{Name: "assets/link", Content: "/etc/passwd", Symlink: true}},
		},
		{
			name: "duplicate entry",
			entries: []zipEntrySpec{
				{Name: "pages/" + validPage.ID + ".json", Content: string(validPageJSON)},
				{Name: "pages/" + validPage.ID + ".json", Content: string(validPageJSON)},
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			archivePath := filepath.Join(dir, "bad.zip")
			writeArchive(t, archivePath, testCase.entries)
			destDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(destDir, "marker"), []byte("keep"), 0o644); err != nil {
				t.Fatal(err)
			}

			err := RestoreWorkspace(context.Background(), destDir, archivePath, nil)
			if err == nil {
				t.Fatal("malicious backup must be rejected")
			}
			if _, statErr := os.Stat(filepath.Join(destDir, "marker")); statErr != nil {
				t.Fatal("rejected restore must leave existing data untouched")
			}
			if _, statErr := os.Stat(filepath.Join(filepath.Dir(destDir), "escape.txt")); statErr == nil {
				t.Fatal("traversal wrote outside the workspace")
			}
		})
	}
}

type zipEntrySpec struct {
	Name    string
	Content string
	Symlink bool
}

func writeArchive(t *testing.T, path string, entries []zipEntrySpec) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.Name, Method: zip.Store}
		if entry.Symlink {
			header.SetMode(0o777 | os.ModeSymlink)
		} else {
			header.SetMode(0o644)
		}
		writerForEntry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writerForEntry.Write([]byte(entry.Content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
