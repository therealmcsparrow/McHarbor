// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testRef = MoveRef{MoveID: "m1", ItemID: "i1"}

// moveState is an agent configured with f's new root, having been configured with its old root
// before, which is the only pair of roots the move ops accept.
func moveState(t *testing.T, f *moveFixture) *dataRootState {
	t.Helper()
	s := newDataRootState(Config{DataDir: t.TempDir()}, InstallKindNative, quietLogger())
	s.dockerRoot = nil
	s.pushed = &dataRootConfig{Root: f.to, Previous: []string{f.from}}
	return s
}

func moveOp(t *testing.T, s *dataRootState, op string, body any, progress func(Progress)) ([]byte, *dataRootOpError) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return s.handleOp(context.Background(), op, raw, progress)
}

func mustOp(t *testing.T, s *dataRootState, op string, body any) []byte {
	t.Helper()
	out, opErr := moveOp(t, s, op, body, nil)
	if opErr != nil {
		t.Fatalf("%s: %+v", op, opErr)
	}
	return out
}

func phaseOf(t *testing.T, s *dataRootState) string {
	t.Helper()
	j, ok, err := s.readJournal(testRef)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		return ""
	}
	return j.Phase
}

// populate writes the small tree every move test uses: plain and private files, a hard link,
// a planted link to /etc/shadow and a 0750 folder.
func populate(t *testing.T, f *moveFixture) {
	t.Helper()
	f.write(t, "a", "alpha", 0o644)
	f.write(t, "dir/b", "bravo", 0o600)
	if err := os.Link(f.src("a"), f.src("dir/c")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/shadow", f.src("link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.src("dir"), 0o750); err != nil {
		t.Fatal(err)
	}
}

func copyBody(f *moveFixture) CopyBody {
	return CopyBody{MoveRef: testRef, From: f.from, To: f.to, Rel: "app"}
}

func deleteBody(f *moveFixture) DeleteBody {
	return DeleteBody{MoveRef: testRef, NewRoot: f.to}
}

// snapshot records the item tree before the move, to judge later whether a copy is complete.
func snapshot(t *testing.T, m dataRootMover, root string) []manifestEntry {
	t.Helper()
	var out []manifestEntry
	for e, err := range m.walk(context.Background(), root, "app") {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

// complete reports whether root/app holds every entry of want, tolerating only write bits a seal removed.
func complete(m dataRootMover, root string, want []manifestEntry, exactModes bool) error {
	_, mism, err := mergeManifest(context.Background(), seqOf(want...), m.walk(context.Background(), root, "app"),
		func(a, b manifestEntry) []string {
			if !exactModes && b.Mode == a.Mode&^0o222 {
				b.Mode = a.Mode
			}
			return diffManifestEntry(a, b, false)
		}, nil)
	if err != nil {
		return err
	}
	if len(mism) > 0 {
		return errors.New(strings.Join(mism, "; "))
	}
	return nil
}

func pathExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestMoveHappyPathCopyVerifySealSwitchDelete(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	want := snapshot(t, f.m, f.from)

	var cr CopyResult
	if err := json.Unmarshal(mustOp(t, s, OpCopy, copyBody(f)), &cr); err != nil || cr.Entries == 0 {
		t.Fatalf("copy result %+v %v", cr, err)
	}
	if p := phaseOf(t, s); p != PhaseCopied {
		t.Fatalf("phase after copy %q", p)
	}
	var vr VerifyResult
	if err := json.Unmarshal(mustOp(t, s, OpVerify, testRef), &vr); err != nil || len(vr.Mismatches) != 0 || len(vr.ManifestSha256) != 64 {
		t.Fatalf("verify %+v %v", vr, err)
	}
	if j, _, err := s.readJournal(testRef); err != nil || j.Phase != PhaseVerified || j.ManifestSha256 != vr.ManifestSha256 {
		t.Fatalf("journal after verify %+v", j)
	}
	mustOp(t, s, OpSeal, testRef)
	if st := statT(t, f.src("a")); st.Mode&0o222 != 0 {
		t.Fatalf("sealed old copy still writable: %o", st.Mode)
	}
	if st := statT(t, f.src("dir")); st.Mode&0o7777 != 0o550 {
		t.Fatalf("sealed dir mode %o, want 0550", st.Mode&0o7777)
	}
	if _, opErr := moveOp(t, s, OpDelete, deleteBody(f), nil); opErr == nil {
		t.Fatal("delete before switched was accepted")
	}
	mustOp(t, s, OpSwitched, testRef)
	var frames int
	out, opErr := moveOp(t, s, OpDelete, deleteBody(f), func(Progress) { frames++ })
	if opErr != nil {
		t.Fatal(opErr)
	}
	var dr DeleteResult
	if err := json.Unmarshal(out, &dr); err != nil || dr.Removed != int64(len(want)) {
		t.Fatalf("delete %+v %v, want %d removed", dr, err, len(want))
	}
	if frames == 0 {
		t.Error("delete sent no progress frame")
	}
	if pathExists(f.src("")) {
		t.Fatal("old copy still present after delete")
	}
	if err := complete(f.m, f.to, want, true); err != nil {
		t.Fatalf("new copy after delete: %v", err)
	}
	if p := phaseOf(t, s); p != PhaseDone {
		t.Fatalf("phase %q, want done", p)
	}
	if _, opErr := moveOp(t, s, OpDelete, deleteBody(f), nil); opErr != nil {
		t.Fatalf("a repeated delete of a done item: %+v", opErr)
	}
}

func switchedMove(t *testing.T) (*moveFixture, *dataRootState, []manifestEntry) {
	t.Helper()
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	want := snapshot(t, f.m, f.from)
	for _, op := range []struct {
		name string
		body any
	}{{OpCopy, copyBody(f)}, {OpVerify, testRef}, {OpSeal, testRef}, {OpSwitched, testRef}} {
		mustOp(t, s, op.name, op.body)
	}
	return f, s, want
}

func TestDeleteRefusesAnOldCopyThatChanged(t *testing.T) {
	f, s, _ := switchedMove(t)
	if err := os.WriteFile(f.src("a"), []byte("ALPHA"), 0o444); err != nil {
		t.Fatal(err)
	}
	if _, opErr := moveOp(t, s, OpDelete, deleteBody(f), nil); opErr == nil || opErr.Code != dataRootCodeOldCopyChanged {
		t.Fatalf("delete = %+v, want %s", opErr, dataRootCodeOldCopyChanged)
	}
	if !pathExists(f.src("a")) || phaseOf(t, s) != PhaseSwitched {
		t.Fatal("a refused delete removed files or moved the phase")
	}
}

func TestDeleteRefusesATamperedManifest(t *testing.T) {
	f, s, _ := switchedMove(t)
	mp := s.manifestPath(testRef)
	raw, err := os.ReadFile(mp)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mp, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, opErr := moveOp(t, s, OpDelete, deleteBody(f), nil); opErr == nil || opErr.Code != dataRootCodeOldCopyChanged {
		t.Fatalf("delete with a changed manifest = %+v", opErr)
	}
	if !pathExists(f.src("a")) {
		t.Fatal("old copy removed")
	}
}

func TestDeleteOnlyBeneathTheOldRootAndNeverInsideTheNewOne(t *testing.T) {
	f, s, _ := switchedMove(t)
	for _, newRoot := range []string{f.from, f.src(""), f.src("dir"), f.base} {
		if _, opErr := moveOp(t, s, OpDelete, DeleteBody{MoveRef: testRef, NewRoot: newRoot}, nil); opErr == nil || opErr.Code != dataRootCodeInUse {
			t.Errorf("delete with new root %s = %+v, want %s", newRoot, opErr, dataRootCodeInUse)
		}
	}
	if _, opErr := moveOp(t, s, OpDelete, DeleteBody{MoveRef: testRef, NewRoot: f.base + "/elsewhere"}, nil); opErr == nil {
		t.Error("delete naming a root the journal does not know was accepted")
	}
	if !pathExists(f.src("a")) || phaseOf(t, s) != PhaseSwitched {
		t.Fatal("a refused delete removed files")
	}
}

func TestDeleteRefusesWhenTheNewCopyIsGone(t *testing.T) {
	f, s, _ := switchedMove(t)
	if err := os.RemoveAll(f.dst("")); err != nil {
		t.Fatal(err)
	}
	if _, opErr := moveOp(t, s, OpDelete, deleteBody(f), nil); opErr == nil || opErr.Code != dataRootCodeMissing {
		t.Fatalf("delete with no new copy = %+v", opErr)
	}
	if !pathExists(f.src("a")) {
		t.Fatal("deleted the only copy")
	}
}

func TestRollbackRemovesTheNewCopyAndRestoresModes(t *testing.T) {
	f, s, want := switchedMove(t)
	mustOp(t, s, OpRollback, testRef)
	if pathExists(f.dst("")) {
		t.Fatal("new copy still present")
	}
	if err := complete(f.m, f.from, want, true); err != nil {
		t.Fatalf("old copy after rollback: %v", err)
	}
	if p := phaseOf(t, s); p != PhaseRolledBack {
		t.Fatalf("phase %q", p)
	}
	mustOp(t, s, OpRollback, testRef)
	mustOp(t, s, OpRollback, MoveRef{MoveID: "never", ItemID: "seen"})
}

func TestRollbackIsRefusedOnceDeletingStarted(t *testing.T) {
	f, s, _ := switchedMove(t)
	j, _, err := s.readJournal(testRef)
	if err != nil {
		t.Fatal(err)
	}
	j.Phase = PhaseDeleting
	if err := s.writeJournal(j); err != nil {
		t.Fatal(err)
	}
	if _, opErr := moveOp(t, s, OpRollback, testRef, nil); opErr == nil {
		t.Fatal("rollback after deleting started was accepted")
	}
	if !pathExists(f.dst("a")) {
		t.Fatal("the refused rollback removed the new copy")
	}
}

func TestCopyRefusesOverlappingRootsAndAForeignPhase(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	for _, b := range []CopyBody{
		{MoveRef: testRef, From: f.from, To: f.from, Rel: "app"},
		{MoveRef: testRef, From: f.from, To: f.src(""), Rel: "app"},
		{MoveRef: testRef, From: f.to + "/..", To: f.to, Rel: "app"},
	} {
		if _, opErr := moveOp(t, s, OpCopy, b, nil); opErr == nil {
			t.Errorf("copy %s -> %s accepted", b.From, b.To)
		}
	}
	mustOp(t, s, OpCopy, copyBody(f))
	if _, opErr := moveOp(t, s, OpCopy, copyBody(f), nil); opErr == nil {
		t.Fatal("a second copy over a copied item was accepted")
	}
}

func TestMoveRequestsSendProgressFrames(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	reqs := newDataRootRequests()
	replies := make(chan *DataRootPayload, 1)
	var frames []Progress
	body, err := json.Marshal(copyBody(f))
	if err != nil {
		t.Fatal(err)
	}
	reqs.start(context.Background(), s, "r1", &DataRootPayload{Op: OpCopy, Body: body},
		func(_ string, p *DataRootPayload) { replies <- p },
		func(_ string, p *DataRootPayload) {
			var pr Progress
			if err := json.Unmarshal(p.Body, &pr); err != nil {
				t.Error(err)
			}
			frames = append(frames, pr)
		})
	res := <-replies
	reqs.wait()
	if res.ErrorCode != "" || len(frames) == 0 {
		t.Fatalf("response %+v, %d frames", res, len(frames))
	}
}

var errSimulatedCrash = errors.New("simulated crash")

// TestCrashPointsNeverLoseBothCopies drives one item through copy, verify, seal, switched and
// delete, killing the agent at every crash point in turn (and, at random, once more during
// recovery). After every crash a complete copy exists, and recovery by the host's rule (§ 8.3)
// ends in rolled back (old copy, original modes, no new copy) or done (new copy, no old copy).
func TestCrashPointsNeverLoseBothCopies(t *testing.T) {
	requireRoot(t)
	total := countCrashPoints(t)
	if total < 20 {
		t.Fatalf("only %d crash points on the happy path; the hooks are not wired", total)
	}
	rng := rand.New(rand.NewPCG(20261205, 1759))
	outcomes := map[string]int{}
	for k := 1; k <= total; k++ {
		for round := 0; round < 2; round++ {
			outcome := crashRun(t, k, rng, round == 1)
			outcomes[outcome]++
		}
	}
	if outcomes[PhaseDone] == 0 || outcomes[PhaseRolledBack] == 0 {
		t.Fatalf("outcomes %v: both endings must be reachable", outcomes)
	}
	t.Logf("%d crash points, outcomes %v", total, outcomes)
}

func setCrashHook(t *testing.T, at int) *int {
	t.Helper()
	n := 0
	old := dataRootCrashHook
	dataRootCrashHook = func(string) error {
		n++
		if n == at {
			return errSimulatedCrash
		}
		return nil
	}
	t.Cleanup(func() { dataRootCrashHook = old })
	return &n
}

func happyPath(f *moveFixture) []struct {
	op   string
	body any
} {
	return []struct {
		op   string
		body any
	}{{OpCopy, copyBody(f)}, {OpVerify, testRef}, {OpSeal, testRef}, {OpSwitched, testRef}, {OpDelete, deleteBody(f)}}
}

func countCrashPoints(t *testing.T) int {
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	n := setCrashHook(t, -1)
	for _, step := range happyPath(f) {
		mustOp(t, s, step.op, step.body)
	}
	return *n
}

func crashRun(t *testing.T, k int, rng *rand.Rand, crashDuringRecovery bool) string {
	t.Helper()
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	want := snapshot(t, f.m, f.from)

	setCrashHook(t, k)
	for _, step := range happyPath(f) {
		if _, opErr := moveOp(t, s, step.op, step.body, nil); opErr != nil {
			break
		}
	}
	assertOneCompleteCopy(t, f, want, k, "after the crash")

	at := -1
	if crashDuringRecovery {
		at = 1 + rng.IntN(12)
	}
	setCrashHook(t, at)
	for attempt := 0; attempt < 10; attempt++ {
		phase := phaseOf(t, s)
		var op string
		var body any
		switch phase {
		case "", PhaseRolledBack:
			assertEnding(t, f, want, k, false)
			return PhaseRolledBack
		case PhaseDone:
			assertEnding(t, f, want, k, true)
			return PhaseDone
		case PhaseSwitched:
			// Past the switch the host may still roll back (health window) or go on to delete.
			if rng.IntN(2) == 0 {
				op, body = OpRollback, testRef
			} else {
				op, body = OpDelete, deleteBody(f)
			}
		case PhaseDeleting:
			op, body = OpDelete, deleteBody(f)
		default:
			op, body = OpRollback, testRef
		}
		if _, opErr := moveOp(t, s, op, body, nil); opErr != nil && !strings.Contains(opErr.Msg, errSimulatedCrash.Error()) {
			t.Fatalf("crash point %d: recovery %s in phase %s refused: %+v", k, op, phase, opErr)
		}
		assertOneCompleteCopy(t, f, want, k, "during recovery from "+phase)
	}
	t.Fatalf("crash point %d: recovery did not finish (phase %s)", k, phaseOf(t, s))
	return ""
}

func assertOneCompleteCopy(t *testing.T, f *moveFixture, want []manifestEntry, k int, when string) {
	t.Helper()
	oldErr := complete(f.m, f.from, want, false)
	newErr := complete(f.m, f.to, want, true)
	if oldErr != nil && newErr != nil {
		t.Fatalf("crash point %d, %s: both copies incomplete: old %v / new %v", k, when, oldErr, newErr)
	}
}

func assertEnding(t *testing.T, f *moveFixture, want []manifestEntry, k int, done bool) {
	t.Helper()
	if done {
		if err := complete(f.m, f.to, want, true); err != nil || pathExists(f.src("")) {
			t.Fatalf("crash point %d ended done but new copy %v, old present %v", k, err, pathExists(f.src("")))
		}
		return
	}
	if err := complete(f.m, f.from, want, true); err != nil || pathExists(f.dst("")) {
		t.Fatalf("crash point %d ended rolled back but old copy %v, new present %v", k, err, pathExists(f.dst("")))
	}
}

func TestMoveCLIServesTheMoveOpsWithProgress(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	dataDir := t.TempDir()
	cfg, err := json.Marshal(dataRootConfig{Root: f.to, Previous: []string{f.from}})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileDurable(filepath.Join(dataDir, "dataroot", "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	run := func(op string, body any, extra ...string) (int, []DataRootPayload) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var out, errOut strings.Builder
		args := append([]string{op, "--data-dir", dataDir}, extra...)
		code := runDataRootCLIWith(args, strings.NewReader(string(raw)), &out, &errOut, newDataRootFS)
		var lines []DataRootPayload
		for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
			var p DataRootPayload
			if err := json.Unmarshal([]byte(l), &p); err != nil {
				t.Fatalf("%s stdout line %q: %v (stderr %s)", op, l, err, errOut.String())
			}
			lines = append(lines, p)
		}
		return code, lines
	}
	code, lines := run(OpCopy, copyBody(f), "--progress")
	if code != 0 || len(lines) < 2 || lines[0].Op != dataRootCLIProgressOp || lines[len(lines)-1].Op != "" {
		t.Fatalf("copy exit %d lines %+v", code, lines)
	}
	for _, step := range []struct {
		op   string
		body any
	}{{OpVerify, testRef}, {OpSeal, testRef}, {OpSwitched, testRef}, {OpDelete, deleteBody(f)}} {
		if code, lines := run(step.op, step.body); code != 0 || len(lines) != 1 {
			t.Fatalf("%s exit %d %+v", step.op, code, lines)
		}
	}
	code, lines = run(OpJournal, struct{}{})
	var jr JournalResult
	if code != 0 || json.Unmarshal(lines[0].Body, &jr) != nil || len(jr.Items) != 1 || jr.Items[0].Phase != PhaseDone {
		t.Fatalf("journal exit %d %+v", code, lines)
	}
	if pathExists(f.src("")) || !pathExists(filepath.Join(f.to, "app", "a")) {
		t.Fatal("the CLI move did not end with only the new copy")
	}
}
