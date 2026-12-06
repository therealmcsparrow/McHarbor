// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func journalState(t *testing.T) *dataRootState {
	t.Helper()
	return &dataRootState{logger: quietLogger(), dataDir: t.TempDir()}
}

func TestJournalRoundTripAndList(t *testing.T) {
	s := journalState(t)
	items := []JournalItem{
		{MoveRef: MoveRef{MoveID: "m2", ItemID: "i1"}, Phase: PhaseCopied, From: "/a", To: "/b", Rel: "x"},
		{MoveRef: MoveRef{MoveID: "m1", ItemID: "i2"}, Phase: PhaseSwitched, From: "/a", To: "/b", Rel: "y", ManifestSha256: "ab"},
		{MoveRef: MoveRef{MoveID: "m1", ItemID: "i1"}, Phase: PhaseCopying, From: "/a", To: "/b", Rel: "z"},
	}
	for _, it := range items {
		if err := s.writeJournal(it); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := s.readJournal(MoveRef{MoveID: "m1", ItemID: "i2"})
	if err != nil || !ok || got != items[1] {
		t.Fatalf("read back %+v %v %v", got, ok, err)
	}
	if _, ok, err := s.readJournal(MoveRef{MoveID: "m9", ItemID: "i1"}); ok || err != nil {
		t.Fatalf("absent item: %v %v", ok, err)
	}

	out, opErr := s.handleOp(context.Background(), OpJournal, []byte(`{}`), nil)
	if opErr != nil {
		t.Fatal(opErr)
	}
	var res JournalResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 || res.Items[0].MoveID != "m1" || res.Items[0].ItemID != "i1" || res.Items[2].MoveID != "m2" {
		t.Fatalf("journal op listed %+v", res.Items)
	}
}

func TestJournalEmptyListsNoItems(t *testing.T) {
	s := journalState(t)
	out, opErr := s.handleOp(context.Background(), OpJournal, []byte(`{}`), nil)
	if opErr != nil {
		t.Fatal(opErr)
	}
	if string(out) != `{"items":[]}` {
		t.Fatalf("empty journal = %s", out)
	}
}

// TestJournalCrashBeforeRenameKeepsTheOldRecord: a crash between the temp write and the rename
// leaves the previous phase readable and the stray temp file out of the list.
func TestJournalCrashBeforeRenameKeepsTheOldRecord(t *testing.T) {
	s := journalState(t)
	ref := MoveRef{MoveID: "m1", ItemID: "i1"}
	if err := s.writeJournal(JournalItem{MoveRef: ref, Phase: PhaseCopying, From: "/a", To: "/b", Rel: "x"}); err != nil {
		t.Fatal(err)
	}
	crash := errors.New("crash")
	old := dataRootCrashHook
	dataRootCrashHook = func(point string) error {
		if point == "journal:before-rename" {
			return crash
		}
		return nil
	}
	t.Cleanup(func() { dataRootCrashHook = old })
	if err := s.writeJournal(JournalItem{MoveRef: ref, Phase: PhaseCopied, From: "/a", To: "/b", Rel: "x"}); !errors.Is(err, crash) {
		t.Fatalf("write = %v, want the crash", err)
	}
	dataRootCrashHook = old
	got, ok, err := s.readJournal(ref)
	if err != nil || !ok || got.Phase != PhaseCopying {
		t.Fatalf("after crash: %+v %v %v", got, ok, err)
	}
	entries, err := os.ReadDir(filepath.Dir(s.journalPath(ref)))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 2 {
		t.Fatalf("the simulated crash left no temp file to ignore: %v", entries)
	}
	out, opErr := s.handleOp(context.Background(), OpJournal, []byte(`{}`), nil)
	if opErr != nil {
		t.Fatal(opErr)
	}
	var res JournalResult
	if err := json.Unmarshal(out, &res); err != nil || len(res.Items) != 1 {
		t.Fatalf("journal op %s %v", out, err)
	}
}

func TestMoveOpsRefuseBadIDsAndRels(t *testing.T) {
	s := journalState(t)
	bodies := map[string]any{
		OpCopy:     CopyBody{MoveRef: MoveRef{MoveID: "../m", ItemID: "i"}, From: "/a", To: "/b", Rel: "x"},
		OpVerify:   MoveRef{MoveID: "m", ItemID: ""},
		OpSeal:     MoveRef{MoveID: "m/x", ItemID: "i"},
		OpSwitched: MoveRef{MoveID: "m", ItemID: ".hidden"},
		OpDelete:   DeleteBody{MoveRef: MoveRef{MoveID: "m", ItemID: "i i"}, NewRoot: "/b"},
		OpRollback: MoveRef{MoveID: "", ItemID: "i"},
	}
	for op, body := range bodies {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		if _, opErr := s.handleOp(context.Background(), op, raw, nil); opErr == nil || opErr.Code != dataRootCodeInvalidPath {
			t.Errorf("%s with %+v = %+v, want %s", op, body, opErr, dataRootCodeInvalidPath)
		}
	}
	for _, rel := range []string{"", ".", "..", "a/b", "/abs"} {
		raw, err := json.Marshal(CopyBody{MoveRef: MoveRef{MoveID: "m", ItemID: "i"}, From: "/a", To: "/b", Rel: rel})
		if err != nil {
			t.Fatal(err)
		}
		if _, opErr := s.handleOp(context.Background(), OpCopy, raw, nil); opErr == nil || opErr.Code != dataRootCodeInvalidPath {
			t.Errorf("copy rel %q = %+v", rel, opErr)
		}
	}
}

func TestPhaseOrder(t *testing.T) {
	order := []string{PhaseCopying, PhaseCopied, PhaseVerified, PhaseSealed, PhaseSwitched, PhaseDeleting, PhaseDone}
	for i := 1; i < len(order); i++ {
		if phaseRank(order[i-1]) >= phaseRank(order[i]) {
			t.Errorf("%s does not come before %s", order[i-1], order[i])
		}
	}
	if phaseRank("bogus") >= 0 {
		t.Error("an unknown phase has a rank")
	}
}
