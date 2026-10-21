package sync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"my-gotion/internal/domain"
)

// folderSpec describes one synced sub-directory of the workspace.
type folderSpec struct {
	dir     string                 // folder name under the workspace root and under the remote root
	include func(name string) bool // which file names take part in sync
	// immutable marks content-addressed folders: a file's name is the hash of its
	// content and never changes, so an unchanged stat means unchanged content and
	// equal sizes mean equal files. That keeps large assets from being re-read.
	immutable bool
}

// syncedFolders is the sync set. Row data lives inside the page documents, so
// pages/ carries database rows too. synced/ holds the canonical content of
// synced blocks, which any page references by ID.
var syncedFolders = []folderSpec{
	{dir: "pages", include: isDocFile},
	{dir: "databases", include: isDocFile},
	{dir: "synced", include: isDocFile},
	{dir: "assets", include: isAssetFile, immutable: true},
}

// isSafeName rejects names that could escape their folder or that are hidden
// (editor droppings, our own temp files).
func isSafeName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, `/\`)
}

// isDocFile selects the JSON documents of pages/, databases/ and synced/.
// Conflict copies are local-only: they are what the user resolves, not
// something to spread.
func isDocFile(name string) bool {
	return isSafeName(name) && strings.HasSuffix(name, ".json") && !strings.Contains(name, ".conflict")
}

// isAssetFile selects assets, skipping the temp files that stores write before
// their atomic rename.
func isAssetFile(name string) bool {
	return isSafeName(name) && !strings.HasSuffix(name, ".tmp") && !strings.Contains(name, ".conflict-")
}

// outcome collects what one SyncNow call changed locally, across its retries.
type outcome struct {
	pulled    []string // workspace-relative paths written from the server, e.g. pages/<id>.json
	removed   []string // paths moved to the local trash because the server deleted them
	conflicts []string // names of the conflict copies created
	held      int      // vanished files restored rather than deleted by the mass-deletion breaker
}

// notifiesOwner reports whether the sync changed local data the owner must
// react to. Indexed files need a projection rebuild; synced-block documents
// are not indexed, but their open instances must reload. Assets alone need
// neither.
func (o *outcome) notifiesOwner() bool {
	relevant := func(p string) bool {
		return strings.HasPrefix(p, "pages/") || strings.HasPrefix(p, "databases/") || strings.HasPrefix(p, "synced/")
	}
	return slices.ContainsFunc(o.pulled, relevant) || slices.ContainsFunc(o.removed, relevant)
}

// run is the state of one sync attempt.
type run struct {
	e          *SyncEngine
	ctx        context.Context
	remote     remoteStore
	remoteRoot string
	meta       *syncMeta
	out        *outcome
	errs       []error // per-file failures that a retry would not fix

	// Set by decideDeletions: whether files that vanished from one side may be
	// deleted from the other, or are restored because too many vanished at once.
	deleteOnServer bool
	deleteLocally  bool
}

// folderPlan is what a scan found in one folder.
type folderPlan struct {
	spec   folderSpec
	local  map[string]os.FileInfo
	remote map[string]remoteInfo
	names  []string // every name on either side, sorted
}

// fileJob is one file of one folder, as seen by both sides and by the last sync.
type fileJob struct {
	spec       folderSpec
	name       string
	key        string // meta key and outcome path: <dir>/<name>
	localPath  string
	remotePath string
	local      os.FileInfo // nil when the file does not exist locally
	remote     *remoteInfo // nil when it does not exist on the server
	base       *FileMeta   // nil when never synced against this server
}

// localContent is a local file read once, so the bytes that are hashed are the
// bytes that get uploaded. size and modTime come from a stat taken before the
// read: a write racing the read then shows up as a stat mismatch next time
// instead of being recorded as synced.
type localContent struct {
	data    []byte
	hash    string
	size    int64
	modTime int64
}

func readLocal(p string) (*localContent, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return &localContent{data: data, hash: ComputeHash(data), size: fi.Size(), modTime: fi.ModTime().UnixMilli()}, nil
}

func metaFrom(c *localContent, ri remoteInfo) FileMeta {
	m := FileMeta{Hash: c.hash, ModTime: c.modTime, Size: c.size}
	m.setRemote(ri)
	return m
}

func listLocal(dir string, include func(name string) bool) (map[string]os.FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read local dir %s: %w", dir, err)
	}
	files := make(map[string]os.FileInfo, len(entries))
	for _, de := range entries {
		if !de.Type().IsRegular() || !include(de.Name()) {
			continue
		}
		if fi, err := de.Info(); err == nil {
			files[de.Name()] = fi
		}
	}
	return files, nil
}

// syncAll scans every folder first and reconciles them afterwards, because the
// mass-deletion breaker has to judge all deletions of a pass together: deleting
// a database removes files from several folders, and half of that must not be
// restored while the rest is deleted.
func (r *run) syncAll() error {
	r.e.setStatus(domain.StateSyncing, "Checking for changes...")
	pruneLocalTrash(filepath.Join(r.e.baseDir, localTrashDir), time.Now().Add(-trashRetention))

	plans := make([]*folderPlan, 0, len(syncedFolders))
	for _, spec := range syncedFolders {
		p, err := r.scan(spec)
		if err != nil {
			return fmt.Errorf("syncing %s: %w", spec.dir, err)
		}
		plans = append(plans, p)
	}
	r.decideDeletions(plans)

	for _, p := range plans {
		r.e.setStatus(domain.StateSyncing, "Syncing "+p.spec.dir+"...")
		if err := r.syncFolder(p); err != nil {
			return fmt.Errorf("syncing %s: %w", p.spec.dir, err)
		}
	}
	return errors.Join(r.errs...)
}

// scan lists one folder on both sides.
func (r *run) scan(spec folderSpec) (*folderPlan, error) {
	localDir := filepath.Join(r.e.baseDir, spec.dir)
	remoteDir := path.Join(r.remoteRoot, spec.dir)
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create local dir %s: %w", localDir, err)
	}

	remote, err := r.remote.list(remoteDir, spec.include)
	if err != nil && r.ctx.Err() == nil && !retryable(err) {
		// Most likely the folder does not exist yet (first sync against this server).
		if mkErr := r.remote.mkdirAll(remoteDir); mkErr != nil {
			err = fmt.Errorf("%w (creating it failed: %v)", err, mkErr)
		} else {
			remote, err = r.remote.list(remoteDir, spec.include)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read remote dir %s: %w", remoteDir, err)
	}
	local, err := listLocal(localDir, spec.include)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(local)+len(remote))
	for name := range local {
		names = append(names, name)
	}
	for name := range remote {
		if _, both := local[name]; !both {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return &folderPlan{spec: spec, local: local, remote: remote, names: names}, nil
}

// massDeleteFloor is how many files a pass may always delete in one direction.
// Beyond it, a pass that would also delete more than half of the files known to
// be in sync is treated as an accident, not an intention.
const massDeleteFloor = 20

// decideDeletions is the mass-deletion circuit breaker. A file that was in sync
// and is now missing on one side was deleted there, unless a whole server was
// wiped or restored from an old backup, or a local folder was emptied by
// accident. Those look the same file by file but not in bulk, so when more than
// massDeleteFloor files, and more than half of all synced files, vanished from
// one side, their deletions are not propagated: the surviving copies are
// restored to the side that lost them instead.
func (r *run) decideDeletions(plans []*folderPlan) {
	var known, localGone, remoteGone int
	for _, p := range plans {
		for _, name := range p.names {
			if _, synced := r.meta.Files[p.spec.dir+"/"+name]; !synced {
				continue
			}
			known++
			_, inRemote := p.remote[name]
			switch {
			case p.local[name] == nil && inRemote:
				localGone++
			case p.local[name] != nil && !inRemote:
				remoteGone++
			}
		}
	}
	massive := func(gone int) bool { return gone > massDeleteFloor && gone*2 > known }

	r.deleteOnServer, r.deleteLocally = !massive(localGone), !massive(remoteGone)
	r.out.held = 0
	if !r.deleteOnServer {
		r.out.held += localGone
	}
	if !r.deleteLocally {
		r.out.held += remoteGone
	}
}

// syncFolder reconciles one scanned folder. Transient remote failures abort the
// pass so SyncNow can retry it; failures tied to a single file are collected in
// r.errs and do not stop the other files from syncing.
func (r *run) syncFolder(p *folderPlan) error {
	for _, name := range p.names {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		var ri *remoteInfo
		if v, ok := p.remote[name]; ok {
			ri = &v
		}
		err := r.syncFile(p.spec, name, p.local[name], ri)
		switch {
		case err == nil:
		case errors.Is(err, errGone), errors.Is(err, fs.ErrNotExist):
			// The file vanished mid-pass; the next pass sees its new state.
		case retryable(err), r.ctx.Err() != nil:
			return err
		default:
			r.errs = append(r.errs, fmt.Errorf("%s/%s: %w", p.spec.dir, name, err))
		}
	}

	// Forget files that are gone from both sides.
	prefix := p.spec.dir + "/"
	for key := range r.meta.Files {
		name, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}
		_, inLocal := p.local[name]
		_, inRemote := p.remote[name]
		if !inLocal && !inRemote {
			r.meta.drop(key)
		}
	}
	// Keep what this folder achieved even if a later folder fails or the app dies.
	return r.meta.save()
}

// syncFile decides one file's fate from a three-way comparison of the local
// file, the server file and the recorded state of the last sync (the base).
// A side counts as changed when it no longer matches the base. Only-local
// changes are uploaded, only-remote changes downloaded, and changes on both
// sides are settled by comparing contents; whatever still differs is a
// conflict, resolved by taking the server version and keeping the local one as
// <name>.conflict-<device>-<ts><ext>. Without a base (first sync, lost state or
// a different server) both sides count as changed, so differing files are never
// silently overwritten.
//
// A file that was in sync and is now missing on one side was deleted there. The
// deletion is propagated only if the surviving copy is unchanged since the base
// (an edit wins over a delete) and the mass-deletion breaker allows it, and the
// deleted copy is moved to a trash (.sync-trash locally, .trash on the server)
// rather than destroyed. A file with no base that is missing on one side is
// simply new on the other.
func (r *run) syncFile(spec folderSpec, name string, local os.FileInfo, remote *remoteInfo) error {
	j := fileJob{
		spec:       spec,
		name:       name,
		key:        spec.dir + "/" + name,
		localPath:  filepath.Join(r.e.baseDir, spec.dir, name),
		remotePath: path.Join(r.remoteRoot, spec.dir, name),
		local:      local,
		remote:     remote,
	}
	if b, ok := r.meta.Files[j.key]; ok {
		j.base = &b
	}

	switch {
	case local == nil && j.base != nil:
		return r.localMissing(j)
	case local == nil:
		return r.download(j)
	case remote == nil && j.base != nil:
		return r.remoteMissing(j)
	case remote == nil:
		c, err := readLocal(j.localPath)
		if err != nil {
			return err
		}
		return r.put(j, c)
	default:
		return r.reconcile(j)
	}
}

// localChanged reports whether the local file differs from the base, returning
// its content when it had to be read. Without a base a file always counts as
// changed.
func (r *run) localChanged(j fileJob) (bool, *localContent, error) {
	if j.base != nil && j.spec.immutable && j.local.Size() == j.base.Size && j.local.ModTime().UnixMilli() == j.base.ModTime {
		return false, nil, nil
	}
	c, err := readLocal(j.localPath)
	if err != nil {
		return false, nil, err
	}
	if j.base != nil && c.hash == j.base.Hash {
		if c.size != j.base.Size || c.modTime != j.base.ModTime {
			// Touched but not edited: remember the new stat.
			m := *j.base
			m.Size, m.ModTime = c.size, c.modTime
			r.meta.set(j.key, m)
		}
		return false, c, nil
	}
	return true, c, nil
}

// reconcile handles a file present on both sides.
func (r *run) reconcile(j fileJob) error {
	remoteChanged := j.base == nil || !j.base.remoteMatches(*j.remote)
	localChanged, c, err := r.localChanged(j)
	if err != nil {
		return err
	}

	switch {
	case !localChanged && !remoteChanged:
		return nil
	case localChanged && !remoteChanged:
		return r.upload(j, c)
	case !localChanged:
		return r.pull(j)
	default:
		return r.resolve(j, c)
	}
}

// upload sends a local edit over a server file that is unchanged since the base.
func (r *run) upload(j fileJob, c *localContent) error {
	// One last look before overwriting: a device that wrote since the listing
	// must not be clobbered.
	cur, found, err := r.remote.stat(j.remotePath)
	if err != nil {
		return err
	}
	if found && !j.base.remoteMatches(cur) {
		j.remote = &cur
		return r.resolve(j, c)
	}
	return r.put(j, c)
}

// put writes the local bytes to the server and records the result as the base.
func (r *run) put(j fileJob, c *localContent) error {
	if err := r.remote.write(j.remotePath, c.data, j.remote); err != nil {
		return err
	}
	cur, found, err := r.remote.stat(j.remotePath)
	if err != nil {
		return err
	}
	if !found {
		return asRemote(fmt.Errorf("%s not found right after upload", j.remotePath))
	}
	r.meta.set(j.key, metaFrom(c, cur))
	logger.Debug("uploaded file", "file", j.key, "bytes", len(c.data))
	return nil
}

// pull handles a server file that changed while the local file did not.
func (r *run) pull(j fileJob) error {
	data, err := r.remote.read(j.remotePath)
	if err != nil {
		return err
	}
	hash := ComputeHash(data)
	if hash == j.base.Hash {
		// Only the server-side metadata moved; the content is what we hold.
		m := *j.base
		m.setRemote(*j.remote)
		r.meta.set(j.key, m)
		return nil
	}
	return r.takeRemote(j, data, hash, j.base.Hash)
}

// download fetches a server file that has no local counterpart.
func (r *run) download(j fileJob) error {
	data, err := r.remote.read(j.remotePath)
	if err != nil {
		return err
	}
	return r.takeRemote(j, data, ComputeHash(data), "")
}

// resolve settles a file that looks changed on both sides by its contents.
func (r *run) resolve(j fileJob, c *localContent) error {
	if j.spec.immutable && int64(len(c.data)) == j.remote.Size {
		// Content-addressed: the name is the content, so equal sizes mean equal files.
		r.meta.set(j.key, metaFrom(c, *j.remote))
		return nil
	}
	data, err := r.remote.read(j.remotePath)
	if err != nil {
		return err
	}
	hash := ComputeHash(data)
	switch {
	case hash == c.hash:
		// Both sides made the same change, or the state was lost: nothing to move.
		r.meta.set(j.key, metaFrom(c, *j.remote))
		return nil
	case j.base != nil && hash == j.base.Hash:
		// The server content is still the last synced one; only its metadata
		// moved. The local edit stands.
		return r.put(j, c)
	default:
		return r.takeRemote(j, data, hash, "")
	}
}

// takeRemote makes the server bytes the local file. A local file whose content
// is neither `replaceable` (the version the caller established as safe to
// replace) nor already the server content is kept as a conflict copy first. The
// local file is re-read here, right before the replacement, so an edit made
// while the download ran is preserved too.
func (r *run) takeRemote(j fileJob, data []byte, hash, replaceable string) error {
	cur, err := readLocal(j.localPath)
	switch {
	case err == nil && cur.hash == hash:
		r.meta.set(j.key, metaFrom(cur, *j.remote))
		return nil
	case err == nil && cur.hash != replaceable:
		if err := r.keepConflictCopy(j, cur.data); err != nil {
			return err
		}
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	}

	if err := writeFileAtomic(j.localPath, data, 0o644); err != nil {
		return err
	}
	fi, err := os.Stat(j.localPath)
	if err != nil {
		return err
	}
	m := FileMeta{Hash: hash, ModTime: fi.ModTime().UnixMilli(), Size: fi.Size()}
	m.setRemote(*j.remote)
	r.meta.set(j.key, m)
	r.out.pulled = append(r.out.pulled, j.key)
	logger.Debug("pulled file", "file", j.key, "bytes", len(data))
	return nil
}

// variantName names a side copy of a file: <stem>.<kind>-<device>-<ts><ext>,
// e.g. <id>.conflict-laptop-1760000000000.json.
func variantName(name, kind, device string, ts int64) string {
	ext := path.Ext(name)
	return fmt.Sprintf("%s.%s-%s-%d%s", strings.TrimSuffix(name, ext), kind, device, ts, ext)
}

// freeVariant picks the first unused variantName in dir, bumping the timestamp
// on a clash so an older copy is never overwritten.
func freeVariant(dir, name, kind, device string) (string, string) {
	ts := time.Now().UnixMilli()
	for {
		variant := variantName(name, kind, device, ts)
		p := filepath.Join(dir, variant)
		if _, err := os.Lstat(p); err != nil {
			return variant, p
		}
		ts++
	}
}

// keepConflictCopy stores data next to the file as <stem>.conflict-<device>-<ts><ext>.
func (r *run) keepConflictCopy(j fileJob, data []byte) error {
	name, p := freeVariant(filepath.Dir(j.localPath), j.name, "conflict", r.e.deviceName)
	if err := writeFileAtomic(p, data, 0o644); err != nil {
		return err
	}
	logger.Warn("kept conflict copy", "file", name, "key", j.key, "device", r.e.deviceName)
	r.out.conflicts = append(r.out.conflicts, name)
	return nil
}

const (
	// localTrashDir holds files the sync removed from disk because the server
	// deleted them; it sits outside the synced folders so it is never synced.
	localTrashDir = ".sync-trash"
	// remoteTrashDir is where files deleted locally are moved on the server
	// instead of being destroyed.
	remoteTrashDir = ".trash"
	// trashRetention is how long those removed copies are kept.
	trashRetention = 30 * 24 * time.Hour
)

// pruneLocalTrash deletes files in the local sync trash older than cutoff.
func pruneLocalTrash(root string, cutoff time.Time) {
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().After(cutoff) {
			return nil
		}
		if d.IsDir() {
			_ = os.Remove(p) // only succeeds when already empty
			return nil
		}
		_ = os.Remove(p)
		return nil
	})
}

// moveLocalToTrash moves a local file whose server copy was deleted into
// <baseDir>/.sync-trash/<dir>/<name>.<ts>, so a propagated delete stays
// recoverable for trashRetention.
func moveLocalToTrash(baseDir, key, localPath string) error {
	dir, name := path.Split(key)
	trashDir := filepath.Join(baseDir, localTrashDir, filepath.FromSlash(dir))
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return err
	}
	ts := time.Now().UnixMilli()
	ext := path.Ext(name)
	for {
		dest := filepath.Join(trashDir, fmt.Sprintf("%s.%d%s", strings.TrimSuffix(name, ext), ts, ext))
		if _, err := os.Lstat(dest); errors.Is(err, fs.ErrNotExist) {
			return os.Rename(localPath, dest)
		}
		ts++
	}
}

// localMissing handles a file that was in sync and is now gone locally: the
// deletion is propagated to the server unless the breaker held it or the server
// copy was edited since, in which case the surviving copy is restored.
func (r *run) localMissing(j fileJob) error {
	if !r.deleteOnServer {
		return r.download(j)
	}
	cur, found, err := r.remote.stat(j.remotePath)
	if err != nil {
		return err
	}
	if !found {
		// Both sides agree: nothing to do but forget the file.
		r.meta.drop(j.key)
		return nil
	}
	if !j.base.remoteMatches(cur) {
		// Edited after it was deleted here: the edit wins over the delete.
		j.remote = &cur
		return r.download(j)
	}
	if err := r.remote.moveToTrash(j.remotePath, r.remoteRoot, remoteTrashDir); err != nil {
		return err
	}
	logger.Debug("moved remote file to trash", "file", j.key)
	r.meta.drop(j.key)
	return nil
}

// remoteMissing handles a file that was in sync and is now gone from the
// server: the deletion is propagated locally unless the breaker held it or the
// local copy was edited since, in which case the local copy is uploaded back.
func (r *run) remoteMissing(j fileJob) error {
	c, err := readLocal(j.localPath)
	if err != nil {
		return err
	}
	if !r.deleteLocally || c.hash != j.base.Hash {
		// An edit wins over a delete on the other side.
		return r.put(j, c)
	}
	if err := moveLocalToTrash(r.e.baseDir, j.key, j.localPath); err != nil {
		return err
	}
	logger.Debug("moved local file to trash", "file", j.key)
	r.meta.drop(j.key)
	r.out.removed = append(r.out.removed, j.key)
	return nil
}
