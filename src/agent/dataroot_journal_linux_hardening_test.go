// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// otherRoot is a real, valid folder beside the fixture's roots that the agent was never configured with.
func otherRoot(t *testing.T, f *moveFixture) string {
	t.Helper()
	p := filepath.Join(f.base, "home")
	if err := os.MkdirAll(filepath.Join(p, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "app", "precious"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCopyOnlyBetweenAPreviousRootAndTheCurrentOne(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	other := otherRoot(t, f)
	s := moveState(t, f)
	for _, b := range []CopyBody{
		{MoveRef: testRef, From: other, To: f.to, Rel: "app"},
		{MoveRef: testRef, From: f.from, To: other, Rel: "app"},
		{MoveRef: testRef, From: f.to, To: f.from, Rel: "app"},
	} {
		if _, opErr := moveOp(t, s, OpCopy, b, nil); opErr == nil || opErr.Code != dataRootCodeDeniedPath {
			t.Errorf("copy %s -> %s = %+v, want %s", b.From, b.To, opErr, dataRootCodeDeniedPath)
		}
	}
	unconfigured := newDataRootState(Config{DataDir: t.TempDir()}, InstallKindNative, quietLogger())
	unconfigured.dockerRoot = nil
	if _, opErr := moveOp(t, unconfigured, OpCopy, copyBody(f), nil); opErr == nil || opErr.Code != dataRootCodeDeniedPath {
		t.Errorf("copy on an agent with no roots history = %+v", opErr)
	}
	if phaseOf(t, s) != "" || pathExists(f.dst("")) {
		t.Fatal("a refused copy wrote a journal or a target")
	}
}

// forgeJournal rewrites the item's journal the way a tampered disk or a forged host could.
func forgeJournal(t *testing.T, s *dataRootState, edit func(*JournalItem)) {
	t.Helper()
	j, ok, err := s.readJournal(testRef)
	if err != nil || !ok {
		t.Fatalf("journal %v %v", ok, err)
	}
	edit(&j)
	if err := s.writeJournal(j); err != nil {
		t.Fatal(err)
	}
}

// TestJournalDrivenOpsRevalidateTheirRoots: a journal pointing at a root the agent was never
// configured with, or at a bad item folder, is refused by every later op and deletes nothing.
func TestJournalDrivenOpsRevalidateTheirRoots(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(f *moveFixture, other string, j *JournalItem)
	}{
		{"from", func(_ *moveFixture, other string, j *JournalItem) { j.From = other }},
		{"to", func(_ *moveFixture, other string, j *JournalItem) { j.To = other }},
		{"rel", func(_ *moveFixture, _ string, j *JournalItem) { j.Rel = ".." }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, s, _ := switchedMove(t)
			other := otherRoot(t, f)
			forgeJournal(t, s, func(j *JournalItem) { tc.edit(f, other, j) })
			for _, step := range []struct {
				op   string
				body any
			}{{OpVerify, testRef}, {OpSeal, testRef}, {OpSwitched, testRef}, {OpDelete, DeleteBody{MoveRef: testRef, NewRoot: f.to}}, {OpRollback, testRef}} {
				if _, opErr := moveOp(t, s, step.op, step.body, nil); opErr == nil {
					t.Errorf("%s with a forged %s accepted", step.op, tc.name)
				}
			}
			for _, p := range []string{filepath.Join(other, "app", "precious"), f.src("a"), f.dst("a")} {
				if !pathExists(p) {
					t.Fatalf("%s removed by an op on a forged journal", p)
				}
			}
		})
	}
}

// TestRollbackLeavesATargetTheCopyDidNotCreate closes the race between the target_exists check
// and the create: a folder that appears in between is refused untouched, and rollback keeps it.
func TestRollbackLeavesATargetTheCopyDidNotCreate(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	old := dataRootCrashHook
	dataRootCrashHook = func(point string) error {
		if point == "copy:before-create" {
			if err := os.MkdirAll(f.dst(""), 0o755); err != nil {
				return err
			}
			return os.WriteFile(f.dst("theirs"), []byte("not ours"), 0o644)
		}
		return nil
	}
	_, opErr := moveOp(t, s, OpCopy, copyBody(f), nil)
	dataRootCrashHook = old
	if opErr == nil || opErr.Code != dataRootCodeTargetExists {
		t.Fatalf("copy over a folder created in the race = %+v, want %s", opErr, dataRootCodeTargetExists)
	}
	if j, _, err := s.readJournal(testRef); err != nil || j.Created {
		t.Fatal("the journal claims a target the copy did not create")
	}
	mustOp(t, s, OpRollback, testRef)
	if b, err := os.ReadFile(f.dst("theirs")); err != nil || string(b) != "not ours" {
		t.Fatalf("rollback removed a target it did not create: %q %v", b, err)
	}
	if phaseOf(t, s) != PhaseRolledBack {
		t.Fatalf("phase %q", phaseOf(t, s))
	}
}

// TestCopyRecordsCreatedOnlyOnceTheTargetIsItsOwn: the journal says created before any byte lands.
func TestCopyRecordsCreatedOnlyOnceTheTargetIsItsOwn(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	sawCreated := false
	old := dataRootCrashHook
	dataRootCrashHook = func(point string) error {
		if point == "copy:entry" && !sawCreated {
			j, _, err := s.readJournal(testRef)
			if err != nil {
				return err
			}
			sawCreated = j.Created
		}
		return nil
	}
	mustOp(t, s, OpCopy, copyBody(f))
	dataRootCrashHook = old
	if !sawCreated {
		t.Fatal("the first entry was copied before the journal recorded the created target")
	}
	var jr JournalResult
	if err := json.Unmarshal(mustOp(t, s, OpJournal, struct{}{}), &jr); err != nil || len(jr.Items) != 1 || !jr.Items[0].Created {
		t.Fatalf("journal %+v %v", jr, err)
	}
}

func TestMoveCLIRefusesRootsWithoutTheAgentsConfig(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	raw, err := json.Marshal(copyBody(f))
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	code := runDataRootCLIWith([]string{OpCopy, "--data-dir", t.TempDir()}, bytes.NewReader(raw), &out, &errOut, newDataRootFS)
	var p DataRootPayload
	if code != 1 || json.Unmarshal([]byte(out.String()), &p) != nil || p.ErrorCode != dataRootCodeDeniedPath {
		t.Fatalf("copy with no config.json: exit %d %s", code, out.String())
	}
	if pathExists(f.dst("")) {
		t.Fatal("refused copy created the target")
	}
}

// rootChangedAgain points the agent at a third root after f's move switched, as an operator
// changing the root while the old copies are still in grace would.
func rootChangedAgain(t *testing.T, f *moveFixture, s *dataRootState) string {
	t.Helper()
	third := filepath.Join(f.base, "third")
	if err := os.MkdirAll(third, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, opErr := moveOp(t, s, OpConfig, ConfigBody{Root: third}, nil); opErr != nil {
		t.Fatalf("config %s: %+v", third, opErr)
	}
	return third
}

func TestAnOlderMoveCanStillDeleteAfterTheRootChangedAgain(t *testing.T) {
	f, s, want := switchedMove(t)
	third := rootChangedAgain(t, f, s)
	mustOp(t, s, OpDelete, deleteBody(f))
	if pathExists(f.src("")) || complete(f.m, f.to, want, true) != nil {
		t.Fatal("the older move's delete did not end with only the new copy")
	}
	if _, opErr := moveOp(t, s, OpCopy, CopyBody{MoveRef: MoveRef{MoveID: "m2", ItemID: "i"}, From: f.from, To: f.to, Rel: "app"}, nil); opErr == nil || opErr.Code != dataRootCodeDeniedPath {
		t.Fatalf("a new copy to the no longer current root %s (current %s) = %+v", f.to, third, opErr)
	}
}

func TestAnOlderMoveCanStillRollBackAfterTheRootChangedAgain(t *testing.T) {
	f, s, want := switchedMove(t)
	rootChangedAgain(t, f, s)
	if _, opErr := moveOp(t, s, OpSwitched, testRef, nil); opErr == nil {
		t.Fatal("switched accepted an item whose new root is no longer current")
	}
	mustOp(t, s, OpRollback, testRef)
	if pathExists(f.dst("")) || complete(f.m, f.from, want, true) != nil {
		t.Fatal("the older move's rollback did not restore the old copy alone")
	}
}

func TestCopyRefusesAnEmptyTargetItDidNotJournal(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	if err := os.MkdirAll(f.dst(""), 0o755); err != nil {
		t.Fatal(err)
	}
	s := moveState(t, f)
	if _, opErr := moveOp(t, s, OpCopy, copyBody(f), nil); opErr == nil || opErr.Code != dataRootCodeTargetExists {
		t.Fatalf("copy into an empty folder nobody journalled = %+v, want %s", opErr, dataRootCodeTargetExists)
	}
	if !pathExists(f.dst("")) || phaseOf(t, s) != "" {
		t.Fatal("the refused copy touched the folder or journalled the item")
	}
}

// TestCopyResumesItsOwnEmptyTarget is the kill between creating the target and journalling
// created: the retry finds its own journal at copying and takes the empty folder over.
func TestCopyResumesItsOwnEmptyTarget(t *testing.T) {
	f := newMoveFixture(t)
	populate(t, f)
	s := moveState(t, f)
	if err := s.writeJournal(JournalItem{MoveRef: testRef, Phase: PhaseCopying, From: f.from, To: f.to, Rel: "app"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(f.dst(""), 0o700); err != nil {
		t.Fatal(err)
	}
	mustOp(t, s, OpCopy, copyBody(f))
	if j, _, err := s.readJournal(testRef); err != nil || j.Phase != PhaseCopied || !j.Created {
		t.Fatalf("journal after the resumed copy %+v", j)
	}
}
