// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// A keep-source relocation copies with the data-root copy engine, verifies the copy against the
// source and leaves the source alone. What it copied is recorded per old location, with one
// manifest per item, so compute_purge can later remove exactly that and only once it still
// hashes the same.

// keepDirName is the folder under the agent's data dir that holds the keep records.
const keepDirName = "compute-keep"

// The phases of a keep record; purging is written before the first name is unlinked.
const (
	keepPhaseKept    = "kept"
	keepPhasePurging = "purging"
	keepPhasePurged  = "purged"
)

// keepItem is one name directly beneath a record's Root the move copied.
type keepItem struct {
	Name     string `json:"name"`
	Dir      bool   `json:"dir"`
	Manifest string `json:"manifest"`
	Sha256   string `json:"sha256"`
	Entries  int64  `json:"entries"`
}

// keepRecord is one old location a keep-source move copied from. Path is what the server named
// (a root, a disk pool or a volume file); Root is the folder the items are names in.
type keepRecord struct {
	Path     string     `json:"path"`
	Root     string     `json:"root"`
	To       string     `json:"to"`
	Kind     string     `json:"kind"`
	Items    []keepItem `json:"items"`
	Phase    string     `json:"phase"`
	KeptAt   time.Time  `json:"keptAt"`
	PurgedAt *time.Time `json:"purgedAt,omitempty"`
	// PathMoves are the path_moved pairs the copy owes the server, held back until the roots
	// switch; RowsAt says which side the server's rows were last told to point at.
	PathMoves []keepPathMove `json:"pathMoves,omitempty"`
	RowsAt    string         `json:"rowsAt,omitempty"`
}

// keepPathMove is one path_moved pair of a keep-source move: an item's old and new path.
type keepPathMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// The sides a keep record's path_moved pairs were last announced towards.
const (
	keepRowsAtFrom = "from"
	keepRowsAtTo   = "to"
)

// keepRecordMu serialises the read-modify-write of keep records outside a purge.
var keepRecordMu sync.Mutex

// keepStore reads and writes keep records under <data-dir>/compute-keep/<id>/.
type keepStore struct{ dir string }

func newKeepStore(dataDir string) *keepStore {
	return &keepStore{dir: filepath.Join(dataDir, keepDirName)}
}

// recordDir names a location's folder by a hash of its path, so no path can escape the store.
func (s *keepStore) recordDir(p string) string {
	sum := sha256.Sum256([]byte(p))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:16]))
}

// manifestName is an item's manifest file, named by a hash for the same reason.
func manifestName(item string) string {
	sum := sha256.Sum256([]byte(item))
	return "item-" + hex.EncodeToString(sum[:8]) + ".jsonl"
}

func (s *keepStore) manifestPath(p, item string) string {
	return filepath.Join(s.recordDir(p), manifestName(item))
}

// validKeepName accepts one path component, which is all an item may be.
func validKeepName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}

func (s *keepStore) load(p string) (keepRecord, bool, error) {
	raw, err := os.ReadFile(filepath.Join(s.recordDir(p), "record.json"))
	if errors.Is(err, os.ErrNotExist) {
		return keepRecord{}, false, nil
	}
	if err != nil {
		return keepRecord{}, false, err
	}
	var rec keepRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return keepRecord{}, false, fmt.Errorf("compute: keep record for %s unreadable: %w", p, err)
	}
	if rec.Path != p {
		return keepRecord{}, false, fmt.Errorf("compute: keep record for %s names %s", p, rec.Path)
	}
	for _, item := range rec.Items {
		if !validKeepName(item.Name) || item.Manifest != manifestName(item.Name) {
			return keepRecord{}, false, fmt.Errorf("compute: keep record for %s holds an invalid item %q", p, item.Name)
		}
	}
	return rec, true, nil
}

// save writes the record durably: temp file, fsync, rename, fsync of the folder.
func (s *keepStore) save(rec keepRecord) error {
	dir := s.recordDir(rec.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".record-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		errlog.Close(tmp)
		errlog.Log(os.Remove(tmp.Name()))
		return err
	}
	if err := tmp.Sync(); err != nil {
		errlog.Close(tmp)
		errlog.Log(os.Remove(tmp.Name()))
		return err
	}
	if err := tmp.Close(); err != nil {
		errlog.Log(os.Remove(tmp.Name()))
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, "record.json")); err != nil {
		errlog.Log(os.Remove(tmp.Name()))
		return err
	}
	return syncDir(dir)
}

// within reports whether p is base or beneath it, on a path-component boundary.
func within(p, base string) bool {
	p, base = filepath.Clean(p), filepath.Clean(base)
	return p == base || base == "/" || strings.HasPrefix(p, base+"/")
}

// keptReloc maps an old location onto its copy, for repairing references the copy still
// makes into the source that stays behind.
type keptReloc struct{ from, to string }

// keptCounterpart returns where p's copy is when p lies in a kept source and the copy exists.
func keptCounterpart(p string, relocs []keptReloc) (string, bool) {
	if p == "" {
		return "", false
	}
	for _, r := range relocs {
		if !within(p, r.from) {
			continue
		}
		moved := r.to + strings.TrimPrefix(filepath.Clean(p), filepath.Clean(r.from))
		if _, err := os.Lstat(moved); err == nil {
			return moved, true
		}
	}
	return "", false
}

// keepRun is one keep-source relocation: the store it records into and what it copied.
type keepRun struct {
	ctx    context.Context //nolint:containedctx // one relocation's lifetime: built and dropped inside a single call, and its copier and walker read it from every recursive step
	store  *keepStore
	m      *linuxMover
	relocs []keptReloc
}

func newKeepRun(ctx context.Context, dataDir string) (*keepRun, error) {
	if dataDir == "" {
		return nil, errors.New("compute: a keep-source move needs the agent's data dir for its record")
	}
	return &keepRun{ctx: ctx, store: newKeepStore(dataDir), m: &linuxMover{hostRoot: "/"}}, nil
}

// keepSource reports whether root lies in a source this run kept, so a repair never edits it.
func (k *keepRun) keepSource(root string) bool {
	if k == nil {
		return false
	}
	for _, r := range k.relocs {
		if overlaps(root, r.from) {
			return true
		}
	}
	return false
}

// keptEntry is one item of a tree job and how its copy went.
type keptEntry struct {
	name string
	dir  bool
	err  error
}

// copyTree copies every name in job.from into job.to and records each one that verifies.
// A name already present in job.to is refused, never merged into.
func (k *keepRun) copyTree(job migrationJob, reporter *migrateReporter) ([]keptEntry, error) {
	if overlaps(job.from, job.to) {
		return nil, fmt.Errorf("compute: %s and %s overlap; a kept source cannot hold its own copy", job.from, job.to)
	}
	if err := os.MkdirAll(job.to, 0o700); err != nil {
		return nil, err
	}
	srcRoot, err := k.m.openRoot(job.from)
	if err != nil {
		return nil, err
	}
	names, err := readNames(srcRoot)
	if err != nil {
		closeFd(srcRoot)
		return nil, err
	}
	var types []uint32
	for _, name := range names { // bounded by the directory's own listing
		var st unix.Stat_t
		if err := unix.Fstatat(srcRoot, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			closeFd(srcRoot)
			return nil, dataRootErrno(err, name)
		}
		types = append(types, st.Mode&unix.S_IFMT)
	}
	closeFd(srcRoot)

	out := make([]keptEntry, 0, len(names))
	var items []keepItem
	for i, name := range names { // bounded by the directory's own listing
		reporter.item(filepath.Join(job.from, name))
		entry := keptEntry{name: name, dir: types[i] == unix.S_IFDIR}
		var item keepItem
		switch types[i] {
		case unix.S_IFDIR:
			item, entry.err = k.copyDir(job.from, job.to, name, job.from, reporter)
		case unix.S_IFREG:
			item, entry.err = k.copyFile(job.from, name, job.to, name, job.from, reporter)
		default:
			entry.err = errors.New("compute: not a regular file or folder; left in place")
		}
		if entry.err == nil {
			items = append(items, item)
		}
		out = append(out, entry)
	}
	if len(items) > 0 {
		if err := k.record(job.from, job.from, job.to, job.kind, items); err != nil {
			return nil, err
		}
	}
	k.relocs = append(k.relocs, keptReloc{from: job.from, to: job.to})
	return out, nil
}

// copyVolume copies one named file to its destination and records it under its own path.
func (k *keepRun) copyVolume(job migrationJob, reporter *migrateReporter) error {
	fromDir, fromName := filepath.Split(job.from)
	toDir, toName := filepath.Split(job.to)
	fromDir, toDir = filepath.Clean(fromDir), filepath.Clean(toDir)
	if !validKeepName(fromName) || !validKeepName(toName) || job.from == job.to {
		return fmt.Errorf("compute: %s cannot be copied to %s", job.from, job.to)
	}
	if err := os.MkdirAll(toDir, 0o700); err != nil {
		return err
	}
	item, err := k.copyFile(fromDir, fromName, toDir, toName, job.from, reporter)
	if err != nil {
		return err
	}
	if err := k.record(job.from, fromDir, toDir, job.kind, []keepItem{item}); err != nil {
		return err
	}
	k.relocs = append(k.relocs, keptReloc{from: job.from, to: job.to})
	return nil
}

// copyDir copies from/name with the data-root engine, verifies it and writes its manifest.
// A copy that does not verify is removed again; the source is never touched.
func (k *keepRun) copyDir(from, to, name, recordPath string, reporter *migrateReporter) (keepItem, error) {
	var last int64
	progress := func(p Progress) {
		reporter.bytes(p.Bytes - last)
		last = p.Bytes
	}
	// Checked first so a refusal before the engine's own create can never remove a folder
	// this run did not make.
	if exists, _, err := k.m.itemState(to, name); err != nil {
		return keepItem{}, err
	} else if exists {
		return keepItem{}, opErr(dataRootCodeTargetExists, filepath.Join(to, name))
	}
	if _, err := k.m.copyItem(k.ctx, from, to, name, false, nil, progress); err != nil {
		if !isOpCode(err, dataRootCodeTargetExists) {
			errlog.Log(k.discardDir(to, name, from))
		}
		return keepItem{}, err
	}
	item := keepItem{Name: name, Dir: true, Manifest: manifestName(name)}
	n, sum, mism, err := k.writeManifest(recordPath, name, func(w *manifestWriter) (int64, []string, error) {
		return k.m.verifyItem(k.ctx, from, to, name, w, nil)
	})
	if err == nil && len(mism) > 0 {
		err = opErr(dataRootCodeChecksum, strings.Join(mism, "; "))
	}
	if err != nil {
		errlog.Log(k.discardDir(to, name, from))
		return keepItem{}, err
	}
	item.Entries, item.Sha256 = n, sum
	return item, nil
}

// discardDir removes a copy this run made and that did not verify.
func (k *keepRun) discardDir(to, name, from string) error {
	_, err := k.m.removeItem(k.ctx, to, name, []string{from}, nil)
	return err
}

// copyFile copies fromDir/fromName to toDir/toName (O_EXCL, data extents only, xattrs, owner,
// mode with setuid/setgid and file capabilities dropped, times), then verifies it.
func (k *keepRun) copyFile(fromDir, fromName, toDir, toName, recordPath string, reporter *migrateReporter) (keepItem, error) {
	src, err := k.m.openRoot(fromDir)
	if err != nil {
		return keepItem{}, err
	}
	defer closeFd(src)
	dst, err := k.m.openRoot(toDir)
	if err != nil {
		return keepItem{}, err
	}
	defer closeFd(dst)
	var st unix.Stat_t
	if err := unix.Fstatat(src, fromName, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return keepItem{}, dataRootErrno(err, fromName)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return keepItem{}, opErr(dataRootCodeNotDirectory, fromName+" is not a regular file")
	}
	mnt, err := mountID(src, "")
	if err != nil {
		return keepItem{}, err
	}
	c := &copier{ctx: k.ctx, dev: uint64(st.Dev), mnt: mnt, dstItem: dst, links: map[devIno]string{}, //nolint:unconvert // Dev width varies by arch
		skipped: []string{}, stripped: []string{}, buf: make([]byte, dataRootCopyChunk)}
	var last int64
	c.progress = progressThrottle{fn: func(p Progress) { reporter.bytes(p.Bytes - last); last = p.Bytes }}
	if err := c.fileAs(src, dst, fromName, toName, &st); err != nil {
		return keepItem{}, err
	}
	c.progress.flush()

	item := keepItem{Name: fromName, Manifest: manifestName(fromName)}
	n, sum, mism, err := k.writeManifest(recordPath, fromName, func(w *manifestWriter) (int64, []string, error) {
		want, err := keptFileEntry(k.ctx, src, fromName, fromName)
		if err != nil {
			return 0, nil, err
		}
		got, err := keptFileEntry(k.ctx, dst, toName, fromName)
		if err != nil {
			return 0, nil, err
		}
		return 1, diffManifestEntry(strippedExpectation(want), got, true), w.write(want)
	})
	if err == nil && len(mism) > 0 {
		err = opErr(dataRootCodeChecksum, strings.Join(mism, "; "))
	}
	if err != nil {
		errlog.Log(unix.Unlinkat(dst, toName, 0))
		return keepItem{}, err
	}
	item.Entries, item.Sha256 = n, sum
	return item, nil
}

// fileAs is copier.file for a destination name that may differ from the source's.
func (c *copier) fileAs(srcFd, dstFd int, fromName, toName string, st *unix.Stat_t) error {
	s, err := openChild(srcFd, fromName, unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return dataRootErrno(err, fromName)
	}
	defer closeFd(s)
	if err := sameInode(s, st, fromName); err != nil {
		return err
	}
	if err := checkMount(s, "", fromName, c.mnt); err != nil {
		return err
	}
	d, err := openChild(dstFd, toName, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return opErr(dataRootCodeTargetExists, toName)
	}
	if err != nil {
		return dataRootErrno(err, toName)
	}
	err = c.data(s, d, st.Size, fromName)
	if err == nil {
		err = unix.Ftruncate(d, st.Size)
	}
	if err == nil {
		err = c.meta(s, d, dstFd, toName, fromName, st)
	}
	if err == nil {
		err = unix.Fsync(d)
	}
	closeFd(d)
	if err != nil {
		errlog.Log(unix.Unlinkat(dstFd, toName, 0))
	}
	return err
}

// keptFileEntry is the manifest line of dirFd/name, hashed with the walk's own content hash, under
// the path rel so a renamed copy compares with its source.
func keptFileEntry(ctx context.Context, dirFd int, name, rel string) (manifestEntry, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(dirFd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return manifestEntry{}, dataRootErrno(err, name)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return manifestEntry{Path: rel, Type: manifestTypeSymlink}, nil
	}
	mnt, err := mountID(dirFd, "")
	if err != nil {
		return manifestEntry{}, err
	}
	w := &walker{ctx: ctx, dev: uint64(st.Dev), mnt: mnt, links: map[devIno]string{}, buf: make([]byte, dataRootCopyChunk)} //nolint:unconvert // Dev width varies by arch
	e, err := w.file(dirFd, name, rel, &st)
	if err != nil {
		return e, err
	}
	// Hard-link grouping only means something inside one walk; a lone file is its own first name.
	e.HardLink = ""
	return e, nil
}

// writeManifest runs fill against the item's manifest file and returns the entry count, the
// manifest's SHA-256 and fill's differences.
func (k *keepRun) writeManifest(recordPath, item string, fill func(*manifestWriter) (int64, []string, error)) (int64, string, []string, error) {
	if err := os.MkdirAll(k.store.recordDir(recordPath), 0o700); err != nil {
		return 0, "", nil, err
	}
	fh, err := os.OpenFile(k.store.manifestPath(recordPath, item), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, "", nil, err
	}
	w := newManifestWriter(fh)
	n, mism, err := fill(w)
	sum, finErr := w.finish()
	if err == nil {
		err = finErr
	}
	if err == nil {
		err = fh.Sync()
	}
	if closeErr := fh.Close(); err == nil {
		err = closeErr
	}
	return n, sum, mism, err
}

// record merges items into the location's record; an item copied again replaces its old entry.
func (k *keepRun) record(p, root, to, kind string, items []keepItem) error {
	rec, ok, err := k.store.load(p)
	if err != nil {
		return err
	}
	if !ok || rec.Phase != keepPhaseKept || rec.Root != root || rec.To != to {
		rec = keepRecord{Path: p, Root: root, To: to, Kind: kind}
	}
	for _, item := range items {
		rec.Items = slices.DeleteFunc(rec.Items, func(have keepItem) bool { return have.Name == item.Name })
		rec.Items = append(rec.Items, item)
	}
	slices.SortFunc(rec.Items, func(a, b keepItem) int { return strings.Compare(a.Name, b.Name) })
	rec.Phase, rec.KeptAt, rec.PurgedAt = keepPhaseKept, time.Now().UTC(), nil
	if rec.RowsAt == "" {
		rec.RowsAt = keepRowsAtFrom
	}
	return k.store.save(rec)
}

// deferPathMoves records the path_moved pairs of one location's copy instead of sending them:
// a row repointed before the roots switch would be left on the copy by a rollback.
func (k *keepRun) deferPathMoves(p string, moves []ComputeMove) error {
	if len(moves) == 0 {
		return nil
	}
	keepRecordMu.Lock()
	defer keepRecordMu.Unlock()
	rec, ok, err := k.store.load(p)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("compute: no keep record for %s to hold its path moves", p)
	}
	for _, move := range moves {
		rec.PathMoves = slices.DeleteFunc(rec.PathMoves, func(have keepPathMove) bool { return have.From == move.From })
		rec.PathMoves = append(rec.PathMoves, keepPathMove{From: move.From, To: move.To})
	}
	rec.RowsAt = keepRowsAtFrom
	return k.store.save(rec)
}

// records lists every keep record in the store; an unreadable one is skipped and logged.
func (s *keepStore) records() []keepRecord {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	var out []keepRecord
	for _, entry := range entries { // bounded by the store's own listing
		if !entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.dir, entry.Name(), "record.json"))
		if err != nil {
			continue
		}
		var rec keepRecord
		if err := json.Unmarshal(raw, &rec); err != nil || s.recordDir(rec.Path) != filepath.Join(s.dir, entry.Name()) {
			errlog.Log(fmt.Errorf("compute: keep record %s unreadable or misplaced", entry.Name()))
			continue
		}
		out = append(out, rec)
	}
	return out
}

// rootOfKind is the current root a keep record's kind follows, or "" for a disk or volume.
func rootOfKind(roots ComputeRoots, kind string) string {
	switch kind {
	case "vm":
		return roots.VMRoot
	case "ct":
		return roots.CTRoot
	case "image":
		return roots.ImageRoot
	}
	return ""
}

// announceKeptSwitches sends a kept move's path_moved pairs once its kind's root points at the
// copy, and the reverse pairs once it points back at the kept source. It reads the roots in
// force, so it is safe after any roots change and sends nothing twice.
func (rt *computeRuntime) announceKeptSwitches(a *Agent) {
	if a == nil || a.cfg.DataDir == "" {
		return
	}
	roots := effectiveRoots(rt)
	store := newKeepStore(a.cfg.DataDir)
	keepRecordMu.Lock()
	defer keepRecordMu.Unlock()
	for _, rec := range store.records() {
		if rec.Phase != keepPhaseKept || len(rec.PathMoves) == 0 {
			continue
		}
		cur := rootOfKind(roots, rec.Kind)
		var next string
		switch {
		case cur == "":
			continue
		case cur == rec.To && rec.RowsAt != keepRowsAtTo:
			next = keepRowsAtTo
		case cur == rec.Path && rec.RowsAt == keepRowsAtTo:
			next = keepRowsAtFrom
		default:
			continue
		}
		for _, pm := range rec.PathMoves {
			move := ComputeMove{Kind: rec.Kind, From: pm.From, To: pm.To}
			if next == keepRowsAtFrom {
				move.From, move.To = pm.To, pm.From
			}
			rt.announcePathMove(move)
		}
		rec.RowsAt = next
		if err := store.save(rec); err != nil {
			rt.logger.Warn("compute: recording announced path moves failed", "path", rec.Path, "error", err)
			continue
		}
		rt.logger.Info("compute: announced a kept move's paths", "path", rec.Path, "towards", next, "moves", len(rec.PathMoves))
	}
}

// isOpCode reports whether err is a move-engine refusal with code.
func isOpCode(err error, code string) bool {
	var op *dataRootOpError
	return errors.As(err, &op) && op.Code == code
}

// cleanAbs is p when it is absolute and already clean.
func cleanAbs(p string) bool { return p != "" && path.IsAbs(p) && path.Clean(p) == p }
