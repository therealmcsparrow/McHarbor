// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// Refusal codes a compute_purge reply carries beside the move engine's own.
const (
	purgeCodeNotKept         = "purge_not_kept"
	purgeCodeOverlapsCurrent = "purge_overlaps_current"
	purgeCodeReferenced      = "purge_referenced"
	purgeCodeInUse           = "purge_in_use"
)

// purgeConfigMaxBytes bounds one guest config the reference scan reads.
const purgeConfigMaxBytes = 8 << 20

// purgeConfigDepth is how deep under a current root the scan looks: <root>/<guest>/snapshots/<id>.json.
const purgeConfigDepth = 3

// purgeMaxDetail bounds the detail lines a refusal carries.
const purgeMaxDetail = 20

// purgeRefusal is a purge stopped by a gate: a closed code and what tripped it.
type purgeRefusal struct {
	code   string
	detail []string
}

func (r *purgeRefusal) Error() string {
	if len(r.detail) == 0 {
		return "compute: purge refused: " + r.code
	}
	return "compute: purge refused: " + r.code + ": " + strings.Join(r.detail, "; ")
}

func refuse(code string, detail ...string) error {
	if len(detail) > purgeMaxDetail {
		detail = append(detail[:purgeMaxDetail], fmt.Sprintf("and %d more", len(detail)-purgeMaxDetail))
	}
	return &purgeRefusal{code: code, detail: detail}
}

// handleComputePurge answers compute_purge_request.
func (rt *computeRuntime) handleComputePurge(ctx context.Context, a *Agent, msg WSMessage) {
	reply := &ComputePayload{Operation: msg.Type}
	if msg.Compute != nil {
		reply.EnvID = msg.Compute.EnvID
	}
	out, err := rt.purge(ctx, a, msg)
	reply.Purge = out
	if err != nil {
		reply.Error = err.Error()
	} else {
		reply.Success = true
	}
	errlog.Log(rt.send(WSMessage{Type: MsgComputePurgeResponse, ID: msg.ID, Compute: reply}))
}

// purge checks, and unless Plan removes, the items a keep-source move recorded for one old
// location. Every refusal comes back as out.Refusal with the error, never as a partial delete:
// the gates run before the first unlink, and the record says purging before it.
func (rt *computeRuntime) purge(ctx context.Context, a *Agent, msg WSMessage) (*ComputePurge, error) {
	if msg.Compute == nil || msg.Compute.Purge == nil {
		return nil, errors.New("compute: compute_purge_request carried no request")
	}
	req := *msg.Compute.Purge
	out := &ComputePurge{Path: req.Path, Plan: req.Plan}
	err := rt.runPurge(ctx, a, req, out)
	if err != nil {
		var r *purgeRefusal
		switch {
		case errors.As(err, &r):
			out.Refusal, out.Detail = r.code, r.detail
		default:
			var op *dataRootOpError
			if errors.As(err, &op) {
				out.Refusal, out.Detail = op.Code, []string{op.Msg}
			}
		}
		rt.logger.Warn("compute: purge refused", "path", req.Path, "refusal", out.Refusal, "error", err)
	}
	return out, err
}

func (rt *computeRuntime) runPurge(ctx context.Context, a *Agent, req ComputePurge, out *ComputePurge) error {
	if !cleanAbs(req.Path) || req.Path == "/" {
		return opErr(dataRootCodeInvalidPath, req.Path)
	}
	if err := validateRoot("purge", req.Path); err != nil {
		return opErr(dataRootCodeInvalidPath, err.Error())
	}
	store := newKeepStore(a.cfg.DataDir)
	rec, ok, err := store.load(req.Path)
	if err != nil {
		return err
	}
	if !ok {
		return refuse(purgeCodeNotKept, req.Path)
	}
	for _, item := range rec.Items {
		out.Items = append(out.Items, item.Name)
	}
	if rec.Phase == keepPhasePurged {
		out.Completed = true
		return nil
	}
	if err := rt.purgeGates(ctx, rec); err != nil {
		return err
	}

	m := &linuxMover{hostRoot: "/"}
	avoid := rt.purgeAvoid(rec)
	// Once the record says purging the delete was already decided: a re-hash of a half-removed
	// item can only fail, so a resumed purge finishes it, still symlink- and mount-safe.
	if rec.Phase == keepPhaseKept {
		n, err := rt.purgeRehash(ctx, m, store, rec, avoid)
		out.Entries = n
		if err != nil {
			return err
		}
	}
	if req.Plan {
		return nil
	}
	if err := rt.rebaseClones(ctx, rec); err != nil {
		return err
	}

	rec.Phase = keepPhasePurging
	if err := store.save(rec); err != nil {
		return err
	}
	for _, item := range rec.Items {
		n, err := purgeItem(ctx, m, rec.Root, item, avoid)
		out.Removed += n
		if err != nil {
			return err
		}
	}
	if rec.Root == rec.Path {
		removeIfEmpty(m, rec.Path)
	}
	now := time.Now().UTC()
	rec.Phase, rec.PurgedAt = keepPhasePurged, &now
	if err := store.save(rec); err != nil {
		return err
	}
	for _, item := range rec.Items {
		errlog.Log(os.Remove(store.manifestPath(rec.Path, item.Name)))
	}
	rt.logger.Info("compute: purged an old location", "path", rec.Path, "items", len(rec.Items), "removed", out.Removed)
	out.Completed = true
	return nil
}

// currentLocations is the three roots this host uses now; pool targets are checked as references.
func (rt *computeRuntime) currentLocations() []string {
	roots := effectiveRoots(rt)
	return []string{roots.VMRoot, roots.CTRoot, roots.ImageRoot}
}

// purgeAvoid lists the inodes the old tree must not reach: the copy and every current location.
func (rt *computeRuntime) purgeAvoid(rec keepRecord) []string {
	avoid := []string{rec.To}
	for _, p := range rt.currentLocations() {
		if p != "" {
			avoid = append(avoid, p)
		}
	}
	return avoid
}

// purgeGates refuses an old location that overlaps a current one, that a registered pool or
// a guest config still names, or that a process holds open.
func (rt *computeRuntime) purgeGates(ctx context.Context, rec keepRecord) error {
	tree := rec.Root == rec.Path
	for _, cur := range append(rt.currentLocations(), rec.To) {
		if cur == "" {
			continue
		}
		// A volume file lives inside a folder that may well still be in use; only the file itself counts.
		if (tree && overlaps(rec.Path, cur)) || (!tree && within(cur, rec.Path)) {
			return refuse(purgeCodeOverlapsCurrent, cur)
		}
	}
	var refs []string
	if tree && rt.poolRegistry != nil {
		rt.poolRegistry.mu.Lock()
		for id, pool := range rt.poolRegistry.state.Pools {
			if pool.Target != "" && filepath.IsAbs(pool.Target) && overlaps(rec.Path, pool.Target) {
				refs = append(refs, "pool "+id+" ("+pool.Target+")")
			}
		}
		rt.poolRegistry.mu.Unlock()
	}
	roots := effectiveRoots(rt)
	refs = append(refs, configsNaming(ctx, []string{roots.VMRoot, roots.CTRoot}, rec.Path)...)
	for _, edge := range chainEdges(ctx, rt.purgeChainStarts(ctx, rec), rec.Path) {
		// A clone whose base was copied is rebased onto the copy by the purge itself, so it
		// only blocks the purge when that cannot be done.
		if _, ok := rt.rebaseTarget(rec, edge); !ok {
			refs = append(refs, edge.start+" backs onto "+edge.backing)
		}
	}
	if len(refs) > 0 {
		return refuse(purgeCodeReferenced, refs...)
	}
	holders, err := holdersUnder(linuxProc{root: "/proc"}, rec.Path)
	if err != nil {
		return err
	}
	if len(holders) > 0 {
		return refuse(purgeCodeInUse, inUseError(rec.Path, holders).Error())
	}
	return nil
}

// configsNaming lists every guest config under roots that names p or a path beneath it. It
// reads JSON only, never follows a symlink, and goes no deeper than a snapshot manifest.
func configsNaming(ctx context.Context, roots []string, p string) []string {
	needles := [][]byte{[]byte(`"` + p + `"`), []byte(`"` + p + `/`)}
	var hits []string
	seen := map[string]bool{}
	for _, root := range roots {
		if root == "" || seen[root] {
			continue
		}
		seen[root] = true
		base := strings.Count(filepath.Clean(root), string(filepath.Separator))
		errlog.Log(filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				return nil //nolint:nilerr // an unreadable folder holds no config this scan can read
			}
			if entry.IsDir() {
				if strings.Count(file, string(filepath.Separator))-base >= purgeConfigDepth {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
				return nil
			}
			if info, err := entry.Info(); err != nil || info.Size() > purgeConfigMaxBytes {
				return nil //nolint:nilerr // a file that vanished or is too large is not a guest config
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return nil //nolint:nilerr // see above
			}
			for _, needle := range needles {
				if bytes.Contains(data, needle) {
					hits = append(hits, file)
					break
				}
			}
			return nil
		}))
	}
	return hits
}

// purgeRehash compares every item with the manifest written when it was copied; any change,
// and any reach into the copy or a current location, refuses the whole purge.
func (rt *computeRuntime) purgeRehash(ctx context.Context, m *linuxMover, store *keepStore, rec keepRecord, avoid []string) (int64, error) {
	var total int64
	var changed []string
	for _, item := range rec.Items {
		path := store.manifestPath(rec.Path, item.Name)
		fh, err := os.Open(path)
		if err != nil {
			return total, refuse(dataRootCodeOldCopyChanged, item.Name+": manifest missing")
		}
		sum, err := sha256Reader(fh)
		errlog.Close(fh)
		if err != nil {
			return total, err
		}
		if sum != item.Sha256 {
			return total, refuse(dataRootCodeOldCopyChanged, item.Name+": manifest does not match its record")
		}
		fh, err = os.Open(path)
		if err != nil {
			return total, err
		}
		n, mism, err := rehashItem(ctx, m, rec.Root, item, fh, avoid)
		errlog.Close(fh)
		total += n
		if err != nil {
			var op *dataRootOpError
			if errors.As(err, &op) && op.Code == dataRootCodeInUse {
				return total, refuse(purgeCodeInUse, item.Name+": "+op.Msg)
			}
			return total, err
		}
		changed = append(changed, mism...)
	}
	if len(changed) > 0 {
		return total, refuse(dataRootCodeOldCopyChanged, changed...)
	}
	return total, nil
}

// rehashItem walks one item afresh and diffs it, exactly, against its manifest.
func rehashItem(ctx context.Context, m *linuxMover, root string, item keepItem, manifest *os.File, avoid []string) (int64, []string, error) {
	exact := func(want, got manifestEntry) []string { return diffManifestEntry(want, got, false) }
	if item.Dir {
		return mergeManifest(ctx, readManifestLines(manifest), m.walkWith(ctx, root, item.Name, walkOpts{forbid: m.identities(avoid)}), exact, nil)
	}
	rootFd, err := m.openRoot(root)
	if err != nil {
		return 0, nil, err
	}
	defer closeFd(rootFd)
	got, err := keptFileEntry(ctx, rootFd, item.Name, item.Name)
	if err != nil {
		return 0, nil, err
	}
	var want manifestEntry
	lines := 0
	for e, err := range readManifestLines(manifest) {
		if err != nil {
			return 0, nil, err
		}
		want = e
		lines++
	}
	if lines != 1 {
		return 0, nil, opErr(dataRootCodeOldCopyChanged, item.Name+": manifest is not one file")
	}
	return 1, exact(want, got), nil
}

// purgeItem removes one recorded item beneath root without following anything; one already
// gone counts as removed, so a resumed purge finishes.
func purgeItem(ctx context.Context, m *linuxMover, root string, item keepItem, avoid []string) (int64, error) {
	if item.Dir {
		return m.removeItem(ctx, root, item.Name, avoid, nil)
	}
	rootFd, err := m.openRoot(root)
	if errors.Is(err, os.ErrNotExist) || isOpCode(err, dataRootCodeMissing) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer closeFd(rootFd)
	var st unix.Stat_t
	err = unix.Fstatat(rootFd, item.Name, &st, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return 0, nil
	}
	if err != nil {
		return 0, dataRootErrno(err, item.Name)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return 0, opErr(dataRootCodeSymlinkInPath, filepath.Join(root, item.Name))
	}
	if err := checkMount(rootFd, item.Name, item.Name, mustMountID(rootFd)); err != nil {
		return 0, err
	}
	if err := unix.Unlinkat(rootFd, item.Name, 0); err != nil {
		return 0, dataRootErrno(err, item.Name)
	}
	return 1, nil
}

// mustMountID is the mount of dirFd, or 0 (which no file is on) when it cannot be read, so the
// mount check that follows refuses rather than passes.
func mustMountID(dirFd int) uint64 {
	id, err := mountID(dirFd, "")
	if err != nil {
		return 0
	}
	return id
}

// removeIfEmpty removes an emptied old location folder; anything still in it keeps it.
func removeIfEmpty(m *linuxMover, p string) {
	parent, err := m.openRoot(filepath.Dir(p))
	if err != nil {
		return
	}
	defer closeFd(parent)
	err = unix.Unlinkat(parent, filepath.Base(p), unix.AT_REMOVEDIR)
	if err != nil && !errors.Is(err, unix.ENOTEMPTY) && !errors.Is(err, unix.EEXIST) && !errors.Is(err, unix.ENOENT) {
		errlog.Log(err)
	}
}

// purgeChainStarts lists every disk whose backing chain must stay clear of the purged location:
// the images under the current roots, every pool target and the copy, plus each started guest's
// QEMU argv disks and the backed-volume ledger, as the images-in-use check reads them.
func (rt *computeRuntime) purgeChainStarts(ctx context.Context, rec keepRecord) []string {
	dirs := append(rt.currentLocations(), rec.To)
	if rt.poolRegistry != nil {
		rt.poolRegistry.mu.Lock()
		for _, pool := range rt.poolRegistry.state.Pools {
			if pool.Target != "" && filepath.IsAbs(pool.Target) {
				dirs = append(dirs, pool.Target)
			}
		}
		rt.poolRegistry.mu.Unlock()
	}
	var starts []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		starts = append(starts, qcow2FilesUnder(ctx, dir)...)
	}
	starts = append(starts, guestArgvFiles(vm.RuntimeRoot())...)
	return append(starts, rt.backedVolumes.volumes()...)
}

// qcow2FilesUnder lists the regular qcow2 files under dir to the guest-config depth, without
// following a symlink.
func qcow2FilesUnder(ctx context.Context, dir string) []string {
	var files []string
	base := strings.Count(filepath.Clean(dir), string(filepath.Separator))
	errlog.Log(filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil //nolint:nilerr // an unreadable folder holds no image this scan can read
		}
		if entry.IsDir() {
			if strings.Count(file, string(filepath.Separator))-base >= purgeConfigDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			if _, ok := qcow2Backing(file); ok {
				files = append(files, file)
			}
		}
		return nil
	}))
	return files
}

// chainEdge is one image outside a purged location whose backing file lies inside it: start is
// the disk the chain was followed from, image the file in the chain that names backing.
type chainEdge struct{ start, image, backing string }

// chainEdges names, for every start whose backing chain, followed to its end, reaches p or a
// path beneath it, the link that does. A start inside p goes with it and is not a reference.
func chainEdges(ctx context.Context, starts []string, p string) []chainEdge {
	canonP := canonicalPath(p)
	inside := func(q string) bool { return within(q, p) || within(canonicalPath(q), canonP) }
	var edges []chainEdge
	seen := map[string]bool{}
	for _, start := range starts {
		if ctx.Err() != nil || seen[start] || inside(start) {
			continue
		}
		seen[start] = true
		current, visited := start, map[string]bool{start: true}
		for depth := 0; depth < maxBackingDepth; depth++ {
			backing, _ := qcow2Backing(current)
			if backing == "" {
				break
			}
			if !filepath.IsAbs(backing) {
				backing = filepath.Join(filepath.Dir(current), backing)
			}
			backing = filepath.Clean(backing)
			if inside(backing) {
				edges = append(edges, chainEdge{start: start, image: current, backing: backing})
				break
			}
			if visited[backing] {
				break
			}
			visited[backing] = true
			current = backing
		}
	}
	return edges
}

// chainsReaching names every start whose backing chain reaches p or a path beneath it.
func chainsReaching(ctx context.Context, starts []string, p string) []string {
	var hits []string
	for _, edge := range chainEdges(ctx, starts, p) {
		hits = append(hits, edge.start+" backs onto "+edge.backing)
	}
	return hits
}

// rebaseTarget is the copy a linked clone can be repointed at before its base is purged: the
// base's counterpart in the copy of a location moved with its source kept. It answers false for
// a record that is a single volume (its copy may be renamed), a base with no copy, and an image a
// process holds open, because a running guest's disk cannot have its backing file rewritten.
func (rt *computeRuntime) rebaseTarget(rec keepRecord, edge chainEdge) (string, bool) {
	if rec.Root != rec.Path {
		return "", false
	}
	target, ok := keptCounterpart(edge.backing, []keptReloc{{from: rec.Path, to: rec.To}})
	if !ok {
		return "", false
	}
	holders, err := holdersUnder(linuxProc{root: "/proc"}, edge.image)
	if err != nil || len(holders) > 0 {
		return "", false
	}
	return target, true
}

// rebaseClones repoints every image outside rec.Path that still names a base inside it onto
// that base's copy, header only (qemu-img rebase -u), so purging the old copy cannot break a
// linked clone. One it cannot repoint refuses the purge, before anything is deleted.
func (rt *computeRuntime) rebaseClones(ctx context.Context, rec keepRecord) error {
	var left []string
	done := map[string]bool{}
	for _, edge := range chainEdges(ctx, rt.purgeChainStarts(ctx, rec), rec.Path) {
		if done[edge.image] {
			continue
		}
		done[edge.image] = true
		target, ok := rt.rebaseTarget(rec, edge)
		if !ok {
			left = append(left, edge.start+" backs onto "+edge.backing)
			continue
		}
		_, format := imageBacking(ctx, edge.image)
		if !rt.rebaseTo(ctx, edge.image, target, format) {
			left = append(left, edge.start+" backs onto "+edge.backing+" (rebasing "+edge.image+" onto "+target+" failed)")
		}
	}
	if len(left) > 0 {
		return refuse(purgeCodeReferenced, left...)
	}
	return nil
}

// qcow2MaxBackingName is qemu's own limit on a backing file name.
const qcow2MaxBackingName = 1023

// qcow2Backing reads a qcow2 header's backing file name straight from the file, so the purge
// gate does not depend on qemu-img being present. ok is false for anything that is not qcow2.
func qcow2Backing(p string) (string, bool) {
	fd, err := unix.Open(p, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", false
	}
	defer closeFd(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG {
		return "", false
	}
	hdr := make([]byte, 20)
	if n, err := unix.Pread(fd, hdr, 0); err != nil || n != len(hdr) {
		return "", false
	}
	be := binary.BigEndian
	if be.Uint32(hdr[0:]) != 0x514649fb {
		return "", false
	}
	if v := be.Uint32(hdr[4:]); v != 2 && v != 3 {
		return "", false
	}
	off, size := be.Uint64(hdr[8:]), be.Uint32(hdr[16:])
	if off == 0 || size == 0 {
		return "", true
	}
	if size > qcow2MaxBackingName || off > uint64(st.Size) || uint64(size) > uint64(st.Size)-off { //nolint:gosec // st.Size of a regular file is never negative
		return "", true
	}
	name := make([]byte, size)
	if n, err := unix.Pread(fd, name, int64(off)); err != nil || n != len(name) { //nolint:gosec // off is bounded by st.Size above
		return "", true
	}
	return string(name), true
}
