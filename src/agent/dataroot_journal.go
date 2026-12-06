// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// Refusal codes the move ops add to the closed set in dataroot_validate.go; the host maps each
// in modules/dataroot/codes.go.
const (
	dataRootCodeTargetExists   = "target_exists"
	dataRootCodeChecksum       = "checksum_mismatch"
	dataRootCodeOldCopyChanged = "old_copy_changed"
	dataRootCodeInUse          = "in_use"
	dataRootCodeNoSpace        = "no_space"
	// dataRootCodeRootMismatch: a root bound into the local helper is not the folder the host's
	// own path names without following a symlink (--verify-bind).
	dataRootCodeRootMismatch = "root_mismatch"
	dataRootJournalMaxItems  = 10000
)

// PhaseRollingBack is written before a rollback removes anything, so a crash in the middle is
// finished by running rollback again rather than read as a clean old copy.
const PhaseRollingBack = "rolling_back"

// dataRootMover is the filesystem half of a move: every path it opens is resolved beneath the
// host root with no symlink followed. Only Linux has one; elsewhere the constructor refuses.
type dataRootMover interface {
	// copyItem calls created once it has itself created to/rel and before the first entry lands.
	// An empty to/rel is taken over only with resume (this item's own journal is at copying).
	copyItem(ctx context.Context, from, to, rel string, resume bool, created func() error, progress func(Progress)) (CopyResult, error)
	walk(ctx context.Context, root, rel string) iter.Seq2[manifestEntry, error]
	verifyItem(ctx context.Context, from, to, rel string, w *manifestWriter, progress func(Progress)) (int64, []string, error)
	checkOld(ctx context.Context, root, rel string, manifest io.Reader, avoid []string) ([]string, error)
	applyModes(ctx context.Context, root, rel string, manifest io.Reader, seal bool) error
	itemState(root, rel string) (exists, dir bool, err error)
	removeItem(ctx context.Context, root, rel string, avoid []string, progress func(Progress)) (int64, error)
	measure(ctx context.Context, root, rel string) (PlanItemResult, error)
	targetExists(root, rel string) (bool, error)
	space(from, to string) (free int64, fsType string, sameFS bool, err error)
	probe(ctx context.Context, dir string, size int64) (int64, error)
}

// dataRootCrashHook lets the crash-point property test stop an op where a kill would; nil in production.
var dataRootCrashHook func(point string) error

func dataRootCrash(point string) error {
	if dataRootCrashHook == nil {
		return nil
	}
	return dataRootCrashHook(point)
}

// phaseRank orders the forward phases; rolling_back, rolled_back and unknown phases rank -1.
func phaseRank(phase string) int {
	return slices.Index([]string{PhaseCopying, PhaseCopied, PhaseVerified, PhaseSealed, PhaseSwitched, PhaseDeleting, PhaseDone}, phase)
}

func opErr(code, msg string) error { return &dataRootOpError{Code: code, Msg: msg} }

// dataRootValidID accepts a move or item id as the host mints them (xid): 1-64 of [A-Za-z0-9_-],
// so an id can never name a path outside the journal folder or collide with a temp file.
func dataRootValidID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func checkRef(ref MoveRef) error {
	if !dataRootValidID(ref.MoveID) || !dataRootValidID(ref.ItemID) {
		return opErr(dataRootCodeInvalidPath, "bad move or item id")
	}
	return nil
}

func (s *dataRootState) journalRoot() string { return filepath.Join(s.dataDir, "dataroot", "journal") }

func (s *dataRootState) journalPath(ref MoveRef) string {
	return filepath.Join(s.journalRoot(), ref.MoveID, ref.ItemID+".json")
}

func (s *dataRootState) manifestPath(ref MoveRef) string {
	return filepath.Join(s.journalRoot(), ref.MoveID, ref.ItemID+".manifest.jsonl")
}

func (s *dataRootState) needJournal() error {
	if s.dataDir == "" {
		return opErr(dataRootCodeMissing, "no data dir for the move journal (--data-dir)")
	}
	return nil
}

func (s *dataRootState) mover() (dataRootMover, error) {
	if s.newMover == nil {
		return nil, opErr(dataRootCodeUnsupported, "no mover")
	}
	return s.newMover(s.hostRoot)
}

// writeJournal records item durably: temp file, fsync, rename, fsync of the folder. A crash at
// any point leaves the previous record or the new one, never a torn file.
func (s *dataRootState) writeJournal(item JournalItem) error {
	dir := filepath.Dir(s.journalPath(item.MoveRef))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := syncDir(s.journalRoot()); err != nil {
		return err
	}
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".journal-*.tmp")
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
	if err := dataRootCrash("journal:before-rename"); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), s.journalPath(item.MoveRef)); err != nil {
		errlog.Log(os.Remove(tmp.Name()))
		return err
	}
	if err := dataRootCrash("journal:after-rename"); err != nil {
		return err
	}
	return syncDir(dir)
}

func (s *dataRootState) readJournal(ref MoveRef) (JournalItem, bool, error) {
	raw, err := os.ReadFile(s.journalPath(ref))
	if errors.Is(err, os.ErrNotExist) {
		return JournalItem{}, false, nil
	}
	if err != nil {
		return JournalItem{}, false, err
	}
	var j JournalItem
	if err := json.Unmarshal(raw, &j); err != nil {
		return JournalItem{}, false, fmt.Errorf("journal %s/%s unreadable: %w", ref.MoveID, ref.ItemID, err)
	}
	return j, true, nil
}

func (s *dataRootState) setPhase(j JournalItem, phase string) (JournalItem, error) {
	j.Phase = phase
	return j, s.writeJournal(j)
}

// journalList returns every item record, sorted by move and item; temp files and manifests are skipped.
func (s *dataRootState) journalList() (JournalResult, error) {
	res := JournalResult{Items: []JournalItem{}}
	moves, err := os.ReadDir(s.journalRoot())
	if errors.Is(err, os.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, err
	}
	for _, mv := range moves { // bounded by dataRootJournalMaxItems below
		if !mv.IsDir() || !dataRootValidID(mv.Name()) {
			continue
		}
		files, err := os.ReadDir(filepath.Join(s.journalRoot(), mv.Name()))
		if err != nil {
			return res, err
		}
		for _, f := range files {
			id, ok := strings.CutSuffix(f.Name(), ".json")
			if !ok || !dataRootValidID(id) {
				continue
			}
			j, found, err := s.readJournal(MoveRef{MoveID: mv.Name(), ItemID: id})
			if err != nil {
				return res, err
			}
			if found {
				res.Items = append(res.Items, j)
			}
			if len(res.Items) >= dataRootJournalMaxItems {
				return res, nil
			}
		}
	}
	slices.SortFunc(res.Items, func(a, b JournalItem) int {
		return strings.Compare(a.MoveID+"/"+a.ItemID, b.MoveID+"/"+b.ItemID)
	})
	return res, nil
}

// lockItem lets one op at a time touch an item; a second one is refused rather than queued.
func (s *dataRootState) lockItem(ref MoveRef) (func(), error) {
	key := ref.MoveID + "/" + ref.ItemID
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy == nil {
		s.busy = map[string]bool{}
	}
	if s.busy[key] {
		return nil, opErr(dataRootCodeFailed, "item "+key+" is busy")
	}
	s.busy[key] = true
	return func() {
		s.mu.Lock()
		delete(s.busy, key)
		s.mu.Unlock()
	}, nil
}

// moveRoots checks both roots as a validate would and refuses a pair where one holds the other,
// so an item can never be copied into, or deleted from under, the other root.
func (s *dataRootState) moveRoots(ctx context.Context, from, to string) (string, string, error) {
	var out [2]string
	for i, raw := range []string{from, to} {
		cleaned, chk := normaliseDataRootPath(raw)
		if chk != nil {
			return "", "", opErr(chk.Code, raw)
		}
		out[i] = cleaned
	}
	if out[0] == out[1] || dataRootUnder(out[0], out[1]) || dataRootUnder(out[1], out[0]) {
		return "", "", opErr(dataRootCodeDeniedPath, "the old and new roots overlap")
	}
	for _, p := range out {
		res, err := s.validate(ctx, p)
		if err != nil {
			return "", "", err
		}
		if !res.OK {
			return "", "", opErr(res.Errors[0].Code, res.Errors[0].Detail)
		}
		if res.Resolved != p {
			return "", "", opErr(dataRootCodeSymlinkInPath, p)
		}
	}
	return out[0], out[1], nil
}

// tiedRoots is moveRoots for every op that touches files: from must be a root this agent was
// configured with before, and to the one it applies now, so neither a forged request nor a forged
// journal can point a copy, delete or rollback at a folder the operator never made a data root.
// olderTo lets delete and rollback finish a move whose new root has since been replaced: to may
// then also be a previous root, the one the item's journal recorded.
func (s *dataRootState) tiedRoots(ctx context.Context, from, to string, olderTo bool) (string, string, error) {
	from, to, err := s.moveRoots(ctx, from, to)
	if err != nil {
		return "", "", err
	}
	cur, prev := s.moveRootsConfig()
	toOK := to == cur || olderTo && slices.Contains(prev, to)
	if !toOK || !slices.Contains(prev, from) {
		return "", "", opErr(dataRootCodeDeniedPath, "a move runs only from a previous data root of this agent to its current one")
	}
	return from, to, nil
}

// checkItem re-validates what a journal record names before an op acts on it: the record is a
// file on disk, and a forged one must not reach a folder outside the two roots.
func (s *dataRootState) checkItem(ctx context.Context, j JournalItem, olderTo bool) error {
	if err := checkRel(j.Rel); err != nil {
		return err
	}
	from, to, err := s.tiedRoots(ctx, j.From, j.To, olderTo)
	if err != nil {
		return err
	}
	if from != j.From || to != j.To {
		return opErr(dataRootCodeInvalidPath, "journal roots are not clean paths")
	}
	return nil
}

func checkRel(rel string) error {
	if !dataRootSafeName(rel) {
		return opErr(dataRootCodeInvalidPath, "item folder must be one path component")
	}
	return nil
}

// moveCopy copies one item. The journal says copying before the first byte lands, so whatever
// a crash leaves under the new root is the agent's to remove on rollback.
func (s *dataRootState) moveCopy(ctx context.Context, b CopyBody, progress func(Progress)) (CopyResult, error) {
	if err := checkRef(b.MoveRef); err != nil {
		return CopyResult{}, err
	}
	if err := checkRel(b.Rel); err != nil {
		return CopyResult{}, err
	}
	if err := s.needJournal(); err != nil {
		return CopyResult{}, err
	}
	from, to, err := s.tiedRoots(ctx, b.From, b.To, false)
	if err != nil {
		return CopyResult{}, err
	}
	unlock, err := s.lockItem(b.MoveRef)
	if err != nil {
		return CopyResult{}, err
	}
	defer unlock()
	j, ok, err := s.readJournal(b.MoveRef)
	if err != nil {
		return CopyResult{}, err
	}
	created, resume := false, false
	if ok {
		switch {
		case j.Phase == PhaseRolledBack:
		case j.Phase == PhaseCopying && j.From == from && j.To == to && j.Rel == b.Rel:
			// A retry keeps the claim of an earlier attempt, so its partial copy stays the rollback's to remove.
			created, resume = j.Created, true
		default:
			return CopyResult{}, opErr(dataRootCodeFailed, "item is already "+j.Phase)
		}
	}
	m, err := s.mover()
	if err != nil {
		return CopyResult{}, err
	}
	// Only this item's own interrupted copy may find a folder there already; copyItem decides
	// whether it is the empty one a kill left behind.
	taken, err := m.targetExists(to, b.Rel)
	if err != nil {
		return CopyResult{}, err
	}
	if taken && !resume {
		return CopyResult{}, opErr(dataRootCodeTargetExists, path.Join(to, b.Rel))
	}
	j = JournalItem{MoveRef: b.MoveRef, Phase: PhaseCopying, From: from, To: to, Rel: b.Rel, Created: created}
	if err := s.writeJournal(j); err != nil {
		return CopyResult{}, err
	}
	res, err := m.copyItem(ctx, from, to, b.Rel, resume, func() error {
		j.Created = true
		return s.writeJournal(j)
	}, progress)
	if err != nil {
		return CopyResult{}, err
	}
	if _, err := s.setPhase(j, PhaseCopied); err != nil {
		return CopyResult{}, err
	}
	return res, nil
}

// itemFor reads the journal record an op after copy needs, refusing an item never copied and
// one whose roots or folder no longer pass the checks a copy would.
func (s *dataRootState) itemFor(ctx context.Context, ref MoveRef, olderTo bool) (JournalItem, error) {
	if err := checkRef(ref); err != nil {
		return JournalItem{}, err
	}
	if err := s.needJournal(); err != nil {
		return JournalItem{}, err
	}
	j, ok, err := s.readJournal(ref)
	if err != nil {
		return JournalItem{}, err
	}
	if !ok {
		return JournalItem{}, opErr(dataRootCodeMissing, "no journal for "+ref.MoveID+"/"+ref.ItemID)
	}
	if err := s.checkItem(ctx, j, olderTo); err != nil {
		return JournalItem{}, err
	}
	return j, nil
}

// moveVerify re-walks both copies from fresh descriptors and stores the manifest only when they
// agree; a mismatch is reported in the result and leaves the item at copied.
func (s *dataRootState) moveVerify(ctx context.Context, ref MoveRef, progress func(Progress)) (VerifyResult, error) {
	j, err := s.itemFor(ctx, ref, false)
	if err != nil {
		return VerifyResult{}, err
	}
	if j.Phase != PhaseCopied && j.Phase != PhaseVerified {
		return VerifyResult{}, opErr(dataRootCodeFailed, "verify needs a copied item, not "+j.Phase)
	}
	unlock, err := s.lockItem(ref)
	if err != nil {
		return VerifyResult{}, err
	}
	defer unlock()
	m, err := s.mover()
	if err != nil {
		return VerifyResult{}, err
	}
	dir := filepath.Dir(s.manifestPath(ref))
	tmp, err := os.CreateTemp(dir, ".manifest-*.tmp")
	if err != nil {
		return VerifyResult{}, err
	}
	keep := false
	defer func() {
		if !keep {
			errlog.Close(tmp)
			errlog.Log(os.Remove(tmp.Name()))
		}
	}()
	w := newManifestWriter(tmp)
	entries, mism, err := m.verifyItem(ctx, j.From, j.To, j.Rel, w, progress)
	if err != nil {
		return VerifyResult{}, err
	}
	if len(mism) > 0 {
		return VerifyResult{Entries: entries, Mismatches: mism}, nil
	}
	sum, err := w.finish()
	if err != nil {
		return VerifyResult{}, err
	}
	if err := tmp.Sync(); err != nil {
		return VerifyResult{}, err
	}
	if err := tmp.Close(); err != nil {
		return VerifyResult{}, err
	}
	keep = true
	if err := os.Rename(tmp.Name(), s.manifestPath(ref)); err != nil {
		errlog.Log(os.Remove(tmp.Name()))
		return VerifyResult{}, err
	}
	if err := syncDir(dir); err != nil {
		return VerifyResult{}, err
	}
	j.ManifestSha256 = sum
	if _, err := s.setPhase(j, PhaseVerified); err != nil {
		return VerifyResult{}, err
	}
	return VerifyResult{ManifestSha256: sum, Entries: entries, Mismatches: []string{}}, nil
}

// openManifest opens the item's manifest after checking it is the one verify recorded.
func (s *dataRootState) openManifest(j JournalItem) (*os.File, error) {
	if j.ManifestSha256 == "" {
		return nil, opErr(dataRootCodeFailed, "item has no verified manifest")
	}
	f, err := os.Open(s.manifestPath(j.MoveRef))
	if err != nil {
		return nil, err
	}
	sum, err := sha256Reader(f)
	if err == nil && sum != j.ManifestSha256 {
		err = opErr(dataRootCodeOldCopyChanged, "manifest does not match its recorded SHA-256")
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		errlog.Close(f)
		return nil, err
	}
	return f, nil
}

// moveSeal makes the old copy read-only; the original modes stay in the manifest for a rollback.
func (s *dataRootState) moveSeal(ctx context.Context, ref MoveRef) error {
	j, err := s.itemFor(ctx, ref, false)
	if err != nil {
		return err
	}
	switch j.Phase {
	case PhaseVerified, PhaseSealed:
	case PhaseSwitched, PhaseDeleting, PhaseDone:
		return nil
	default:
		return opErr(dataRootCodeFailed, "seal needs a verified item, not "+j.Phase)
	}
	unlock, err := s.lockItem(ref)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := s.mover()
	if err != nil {
		return err
	}
	f, err := s.openManifest(j)
	if err != nil {
		return err
	}
	defer errlog.Close(f)
	if j.Phase == PhaseVerified {
		if j, err = s.setPhase(j, PhaseSealed); err != nil {
			return err
		}
	}
	return m.applyModes(ctx, j.From, j.Rel, f, true)
}

// moveSwitched records that the host repointed the workload to the new copy.
func (s *dataRootState) moveSwitched(ctx context.Context, ref MoveRef) error {
	j, err := s.itemFor(ctx, ref, false)
	if err != nil {
		return err
	}
	switch j.Phase {
	case PhaseSealed:
	case PhaseSwitched, PhaseDeleting, PhaseDone:
		return nil
	default:
		return opErr(dataRootCodeFailed, "switched needs a sealed item, not "+j.Phase)
	}
	unlock, err := s.lockItem(ref)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = s.setPhase(j, PhaseSwitched)
	return err
}

// overlaps reports whether a and b are the same path or one holds the other.
func overlaps(a, b string) bool { return a == b || dataRootUnder(a, b) || dataRootUnder(b, a) }

// moveDelete removes the old copy: only the item folder beneath the old root, never when it
// overlaps the new root, only while the new copy exists, and only after the old copy still
// matches its manifest. A delete resumed from deleting skips the re-hash: it already passed.
func (s *dataRootState) moveDelete(ctx context.Context, b DeleteBody, progress func(Progress)) (DeleteResult, error) {
	j, err := s.itemFor(ctx, b.MoveRef, true)
	if err != nil {
		return DeleteResult{}, err
	}
	switch j.Phase {
	case PhaseDone:
		return DeleteResult{}, nil
	case PhaseSwitched, PhaseDeleting:
	default:
		return DeleteResult{}, opErr(dataRootCodeFailed, "delete needs a switched item, not "+j.Phase)
	}
	newRoot, chk := normaliseDataRootPath(b.NewRoot)
	if chk != nil {
		return DeleteResult{}, opErr(chk.Code, b.NewRoot)
	}
	oldItem, newItem := path.Join(j.From, j.Rel), path.Join(j.To, j.Rel)
	if overlaps(oldItem, newRoot) || overlaps(oldItem, j.To) || overlaps(oldItem, newItem) {
		return DeleteResult{}, opErr(dataRootCodeInUse, oldItem+" overlaps the new root")
	}
	if newRoot != j.To {
		return DeleteResult{}, opErr(dataRootCodeFailed, "new root differs from the one the item was copied to")
	}
	unlock, err := s.lockItem(b.MoveRef)
	if err != nil {
		return DeleteResult{}, err
	}
	defer unlock()
	m, err := s.mover()
	if err != nil {
		return DeleteResult{}, err
	}
	exists, dir, err := m.itemState(j.To, j.Rel)
	if err != nil {
		return DeleteResult{}, err
	}
	if !exists || !dir {
		return DeleteResult{}, opErr(dataRootCodeMissing, "the new copy "+newItem+" is not there")
	}
	avoid := []string{j.To, newItem}
	if j.Phase == PhaseSwitched {
		f, err := s.openManifest(j)
		if err != nil {
			return DeleteResult{}, err
		}
		mism, err := m.checkOld(ctx, j.From, j.Rel, f, avoid)
		errlog.Close(f)
		if err != nil {
			return DeleteResult{}, err
		}
		if len(mism) > 0 {
			return DeleteResult{}, opErr(dataRootCodeOldCopyChanged, mism[0])
		}
		if j, err = s.setPhase(j, PhaseDeleting); err != nil {
			return DeleteResult{}, err
		}
	}
	removed, err := m.removeItem(ctx, j.From, j.Rel, avoid, progress)
	if err != nil {
		return DeleteResult{}, err
	}
	if _, err := s.setPhase(j, PhaseDone); err != nil {
		return DeleteResult{}, err
	}
	return DeleteResult{Removed: removed}, nil
}

// moveRollback removes the new copy the copy created and gives the old one back its modes. It is refused once a
// delete started, because then the new copy may be the only one left.
func (s *dataRootState) moveRollback(ctx context.Context, ref MoveRef) error {
	if err := checkRef(ref); err != nil {
		return err
	}
	if err := s.needJournal(); err != nil {
		return err
	}
	j, ok, err := s.readJournal(ref)
	if err != nil {
		return err
	}
	if !ok || j.Phase == PhaseRolledBack {
		return nil
	}
	if j.Phase == PhaseDeleting || j.Phase == PhaseDone {
		return opErr(dataRootCodeFailed, "rollback refused: the old copy is being or was deleted")
	}
	if err := s.checkItem(ctx, j, true); err != nil {
		return err
	}
	oldItem, newItem := path.Join(j.From, j.Rel), path.Join(j.To, j.Rel)
	if overlaps(oldItem, newItem) || overlaps(newItem, j.From) {
		return opErr(dataRootCodeInUse, newItem+" overlaps the old copy")
	}
	unlock, err := s.lockItem(ref)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := s.mover()
	if err != nil {
		return err
	}
	if j, err = s.setPhase(j, PhaseRollingBack); err != nil {
		return err
	}
	// A target the copy did not create (the copy was refused, or crashed before it claimed one)
	// belongs to someone else and is never removed.
	if j.Created {
		if _, err := m.removeItem(ctx, j.To, j.Rel, []string{j.From, oldItem}, nil); err != nil {
			return err
		}
	}
	if j.ManifestSha256 != "" {
		f, err := s.openManifest(j)
		if err != nil {
			return err
		}
		err = m.applyModes(ctx, j.From, j.Rel, f, false)
		errlog.Close(f)
		if err != nil {
			return err
		}
	}
	_, err = s.setPhase(j, PhaseRolledBack)
	return err
}
