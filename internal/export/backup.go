package export

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	storagefs "my-gotion/internal/storage/fs"
)

// maxDocumentSize caps a JSON document read from a backup. Page files are
// small; the limit keeps a corrupt archive from exhausting memory.
const maxDocumentSize = 64 << 20

// BackupOptions describes a whole-workspace backup.
type BackupOptions struct {
	// BaseDir is the workspace data root.
	BaseDir string
	// Context cancels the archive between files. Nil means no cancellation.
	Context context.Context
	// Progress receives the number of finished files and the total.
	Progress func(done, total int)
}

type backupFile struct {
	abs  string
	rel  string
	info os.FileInfo
}

// CreateBackup writes pages/, databases/, synced/, assets/ and
// sync_config.json to w. The SQLite cache, sync bookkeeping, the sync trash
// and conflict copies are deliberately left out: they are either rebuildable
// or device-local.
func CreateBackup(w io.Writer, opts BackupOptions) error {
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	files, err := collectBackupFiles(opts.BaseDir)
	if err != nil {
		return err
	}
	if opts.Progress != nil {
		opts.Progress(0, len(files))
	}

	zw := zip.NewWriter(w)
	for index, file := range files {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		source, err := os.Open(file.abs)
		if err != nil {
			return fmt.Errorf("failed to open %s for backup: %w", file.rel, err)
		}
		header := &zip.FileHeader{Name: file.rel, Method: zip.Deflate, Modified: file.info.ModTime()}
		header.SetMode(0o644)
		writer, err := zw.CreateHeader(header)
		if err != nil {
			source.Close()
			return fmt.Errorf("failed to create backup entry %s: %w", file.rel, err)
		}
		if _, err := io.Copy(writer, source); err != nil {
			source.Close()
			return fmt.Errorf("failed to back up %s: %w", file.rel, err)
		}
		if err := source.Close(); err != nil {
			return fmt.Errorf("failed to close %s after backup: %w", file.rel, err)
		}
		if opts.Progress != nil {
			opts.Progress(index+1, len(files))
		}
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("failed to finish backup archive: %w", err)
	}
	return nil
}

func collectBackupFiles(baseDir string) ([]backupFile, error) {
	var files []backupFile
	for _, dir := range []string{"pages", "databases", "synced", "assets"} {
		root := filepath.Join(baseDir, dir)
		err := filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if entry.IsDir() {
				if strings.Contains(entry.Name(), ".sync-trash") {
					return filepath.SkipDir
				}
				// The data directories are flat; nested entries would make
				// the archive unrestorable by our own validator.
				if current != root {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			name := entry.Name()
			if strings.Contains(name, ".conflict-") || strings.HasSuffix(name, ".tmp") {
				return nil
			}
			if dir == "pages" || dir == "databases" || dir == "synced" {
				if err := validateDocumentName(name); err != nil {
					return nil
				}
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(baseDir, current)
			if err != nil {
				return err
			}
			files = append(files, backupFile{abs: current, rel: filepath.ToSlash(rel), info: info})
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to scan %s: %w", root, err)
		}
	}

	config := filepath.Join(baseDir, "sync_config.json")
	if info, err := os.Stat(config); err == nil && info.Mode().IsRegular() {
		files = append(files, backupFile{abs: config, rel: "sync_config.json", info: info})
	}

	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, nil
}

// RestoreWorkspace replaces the workspace data directories with the contents
// of a backup archive. Every entry is validated before anything is swapped:
// absolute paths, "..", backslashes, symlinks, non-UUID document names and
// malformed JSON are rejected. Extraction goes to a staging directory beside
// the live data, and the live directories are then replaced by rename.
func RestoreWorkspace(ctx context.Context, baseDir, zipPath string, progress func(done, total int)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !filepath.IsAbs(zipPath) {
		return fmt.Errorf("backup path must be absolute: %s", zipPath)
	}
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("failed to open backup archive: %w", err)
	}
	defer reader.Close()

	if err := validateRestoreEntries(reader.File); err != nil {
		return err
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return fmt.Errorf("failed to create workspace directory: %w", err)
	}

	staging, err := os.MkdirTemp(baseDir, ".restore-staging-")
	if err != nil {
		return fmt.Errorf("failed to create restore staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	for _, dir := range []string{"pages", "databases", "synced", "assets"} {
		if err := os.MkdirAll(filepath.Join(staging, dir), 0o755); err != nil {
			return fmt.Errorf("failed to prepare staging directory: %w", err)
		}
	}

	total := len(reader.File)
	done := 0
	for _, entry := range reader.File {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if entry.FileInfo().IsDir() {
			done++
			if progress != nil {
				progress(done, total)
			}
			continue
		}
		if err := extractRestoreEntry(staging, entry); err != nil {
			return err
		}
		done++
		if progress != nil {
			progress(done, total)
		}
	}

	if err := swapWorkspaceDirectories(baseDir, staging); err != nil {
		return err
	}
	return nil
}

func validateRestoreEntries(entries []*zip.File) error {
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		name := entry.Name
		if strings.HasSuffix(name, "/") {
			segments, err := archiveSegments(name)
			if err != nil {
				return err
			}
			if len(segments) != 1 || !isRestoreDirectory(segments[0]) {
				return fmt.Errorf("backup contains unsupported directory %q", name)
			}
			continue
		}
		segments, err := archiveSegments(name)
		if err != nil {
			return err
		}
		if seen[name] {
			return fmt.Errorf("backup contains duplicate entry %q", name)
		}
		seen[name] = true

		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("backup entry %q is a symlink", name)
		}
		if !entry.FileInfo().IsDir() && !mode.IsRegular() && mode != 0 {
			return fmt.Errorf("backup entry %q is not a regular file", name)
		}

		switch segments[0] {
		case "sync_config.json":
			if len(segments) != 1 {
				return fmt.Errorf("unexpected file below sync_config.json: %q", name)
			}
		case "pages", "databases", "synced":
			if len(segments) != 2 {
				return fmt.Errorf("unexpected nested document path %q", name)
			}
			if err := validateDocumentName(segments[1]); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		case "assets":
			if len(segments) != 2 || segments[1] == "" || segments[1] == "." || segments[1] == ".." {
				return fmt.Errorf("unsupported asset path %q", name)
			}
		default:
			return fmt.Errorf("backup contains unsupported entry %q", name)
		}
	}
	return nil
}

func archiveSegments(name string) ([]string, error) {
	if name == "" {
		return nil, errors.New("backup contains an empty entry name")
	}
	if strings.ContainsRune(name, '\\') {
		return nil, fmt.Errorf("backup entry %q contains a backslash", name)
	}
	if strings.ContainsRune(name, 0) {
		return nil, fmt.Errorf("backup entry %q contains a NUL byte", name)
	}
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || path.IsAbs(trimmed) {
		return nil, fmt.Errorf("backup entry %q is absolute", name)
	}
	segments := strings.Split(trimmed, "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return nil, fmt.Errorf("backup entry %q is not a clean relative path", name)
		}
	}
	if path.Clean(trimmed) != trimmed {
		return nil, fmt.Errorf("backup entry %q is not a clean relative path", name)
	}
	if strings.Contains(segments[0], ":") {
		return nil, fmt.Errorf("backup entry %q uses a drive prefix", name)
	}
	return segments, nil
}

func isRestoreDirectory(name string) bool {
	switch name {
	case "pages", "databases", "synced", "assets":
		return true
	default:
		return false
	}
}

func validateDocumentName(name string) error {
	if !strings.HasSuffix(name, ".json") {
		return fmt.Errorf("document %q is not a .json file", name)
	}
	id := strings.TrimSuffix(name, ".json")
	if err := storagefs.ValidateID(id); err != nil {
		return fmt.Errorf("document %q does not have a UUID name", name)
	}
	return nil
}

func extractRestoreEntry(staging string, entry *zip.File) error {
	segments, err := archiveSegments(entry.Name)
	if err != nil {
		return err
	}

	switch segments[0] {
	case "sync_config.json":
		data, err := readZipEntry(entry, maxDocumentSize)
		if err != nil {
			return err
		}
		var config map[string]any
		if err := json.Unmarshal(data, &config); err != nil {
			return fmt.Errorf("sync_config.json is not valid JSON: %w", err)
		}
		return writeStagedFile(staging, "sync_config.json", data)

	case "pages":
		id := strings.TrimSuffix(segments[1], ".json")
		data, err := readZipEntry(entry, maxDocumentSize)
		if err != nil {
			return err
		}
		var doc storagefs.PageDoc
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("page %s is not valid JSON: %w", segments[1], err)
		}
		if doc.ID != id {
			return fmt.Errorf("page %s contains id %q", segments[1], doc.ID)
		}
		return writeStagedFile(staging, path.Join("pages", segments[1]), data)

	case "databases":
		id := strings.TrimSuffix(segments[1], ".json")
		data, err := readZipEntry(entry, maxDocumentSize)
		if err != nil {
			return err
		}
		var doc storagefs.DatabaseDoc
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("database %s is not valid JSON: %w", segments[1], err)
		}
		if doc.ID != id {
			return fmt.Errorf("database %s contains id %q", segments[1], doc.ID)
		}
		return writeStagedFile(staging, path.Join("databases", segments[1]), data)

	case "synced":
		id := strings.TrimSuffix(segments[1], ".json")
		data, err := readZipEntry(entry, maxDocumentSize)
		if err != nil {
			return err
		}
		var doc storagefs.SyncedBlockDoc
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("synced block %s is not valid JSON: %w", segments[1], err)
		}
		if doc.ID != id {
			return fmt.Errorf("synced block %s contains id %q", segments[1], doc.ID)
		}
		return writeStagedFile(staging, path.Join("synced", segments[1]), data)

	case "assets":
		return extractAsset(staging, segments[1], entry)
	}
	return fmt.Errorf("unsupported backup entry %q", entry.Name)
}

func readZipEntry(entry *zip.File, limit int64) ([]byte, error) {
	reader, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", entry.Name, err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", entry.Name, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", entry.Name, limit)
	}
	return data, nil
}

func writeStagedFile(staging, rel string, data []byte) error {
	target := filepath.Join(staging, filepath.FromSlash(rel))
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("failed to create staged file %s: %w", rel, err)
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return fmt.Errorf("failed to write staged file %s: %w", rel, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close staged file %s: %w", rel, err)
	}
	return nil
}

func extractAsset(staging, name string, entry *zip.File) error {
	target := filepath.Join(staging, "assets", name)
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("failed to create staged asset %s: %w", name, err)
	}
	reader, err := entry.Open()
	if err != nil {
		file.Close()
		return fmt.Errorf("failed to read asset %s: %w", name, err)
	}
	_, copyErr := io.Copy(file, reader)
	closeReaderErr := reader.Close()
	closeFileErr := file.Close()
	if copyErr != nil {
		return fmt.Errorf("failed to extract asset %s: %w", name, copyErr)
	}
	if closeReaderErr != nil {
		return fmt.Errorf("failed to verify asset %s: %w", name, closeReaderErr)
	}
	if closeFileErr != nil {
		return fmt.Errorf("failed to close asset %s: %w", name, closeFileErr)
	}
	return nil
}

type swapItem struct {
	name      string
	staged    string
	current   string
	backup    string
	movedOld  bool
	installed bool
	optional  bool
}

// swapWorkspaceDirectories replaces pages/, databases/, synced/, assets/ and,
// when the archive carries one, sync_config.json. Each item is swapped with a
// rename, so a reader never observes a half-written directory. If a rename
// fails, the already-moved items are rolled back.
func swapWorkspaceDirectories(baseDir, staging string) error {
	backupDir, err := os.MkdirTemp(baseDir, ".restore-old-")
	if err != nil {
		return fmt.Errorf("failed to create restore backup directory: %w", err)
	}
	defer os.RemoveAll(backupDir)

	items := []*swapItem{
		{name: "pages", staged: filepath.Join(staging, "pages"), current: filepath.Join(baseDir, "pages"), backup: filepath.Join(backupDir, "pages")},
		{name: "databases", staged: filepath.Join(staging, "databases"), current: filepath.Join(baseDir, "databases"), backup: filepath.Join(backupDir, "databases")},
		{name: "synced", staged: filepath.Join(staging, "synced"), current: filepath.Join(baseDir, "synced"), backup: filepath.Join(backupDir, "synced")},
		{name: "assets", staged: filepath.Join(staging, "assets"), current: filepath.Join(baseDir, "assets"), backup: filepath.Join(backupDir, "assets")},
		{
			name:     "sync_config.json",
			staged:   filepath.Join(staging, "sync_config.json"),
			current:  filepath.Join(baseDir, "sync_config.json"),
			backup:   filepath.Join(backupDir, "sync_config.json"),
			optional: true,
		},
	}

	for _, item := range items {
		if item.optional {
			if _, err := os.Stat(item.staged); err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return rollbackSwap(items, err)
			}
		}
		if _, err := os.Lstat(item.current); err == nil {
			if err := os.Rename(item.current, item.backup); err != nil {
				return rollbackSwap(items, fmt.Errorf("failed to move %s aside: %w", item.name, err))
			}
			item.movedOld = true
		}
		if err := os.Rename(item.staged, item.current); err != nil {
			return rollbackSwap(items, fmt.Errorf("failed to install %s: %w", item.name, err))
		}
		item.installed = true
	}
	return nil
}

func rollbackSwap(items []*swapItem, cause error) error {
	var rollbackErrors []string
	for index := len(items) - 1; index >= 0; index-- {
		item := items[index]
		if item.installed {
			if err := os.Rename(item.current, item.staged); err != nil {
				rollbackErrors = append(rollbackErrors, err.Error())
			}
		}
		if item.movedOld {
			if err := os.Rename(item.backup, item.current); err != nil {
				rollbackErrors = append(rollbackErrors, err.Error())
			}
		}
	}
	if len(rollbackErrors) > 0 {
		return fmt.Errorf("%w (rollback also failed: %s)", cause, strings.Join(rollbackErrors, "; "))
	}
	return cause
}
