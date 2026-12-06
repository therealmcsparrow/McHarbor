// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
)

// fakeRunner runs backup plans with a fixed outcome and records which ran.
type fakeRunner struct {
	status string
	err    error
	ran    []string
	log    *eventLog
	// block, when set, holds every run until it is closed, so a test can watch the phase meanwhile.
	block chan struct{}
}

func (r *fakeRunner) RunAdhoc(context.Context, string, string, backup.RunInput) (any, error) {
	return nil, errors.New("unused")
}

func (r *fakeRunner) RunPlan(_ context.Context, planID string) (any, error) {
	r.ran = append(r.ran, planID)
	r.log.add("backup:" + planID)
	if r.block != nil {
		<-r.block
	}
	if r.err != nil {
		return nil, r.err
	}
	return map[string]string{"id": "run-" + planID, "status": r.status}, nil
}

func (r *fakeRunner) Download(context.Context, string) (*backup.Download, error) { return nil, nil }
func (r *fakeRunner) Restore(context.Context, string, backup.RestoreInput) (any, error) {
	return nil, nil
}
func (r *fakeRunner) ListPlans(context.Context, string, string) (any, error) { return nil, nil }
func (r *fakeRunner) ListRuns(context.Context, string, string) (any, error)  { return nil, nil }
func (r *fakeRunner) Run(context.Context, string) (any, error)               { return nil, nil }
func (r *fakeRunner) CancelRun(context.Context, string) (any, error)         { return nil, nil }
func (r *fakeRunner) DeleteRun(context.Context, string) (bool, error)        { return false, nil }

// inGrace moves workload "a" through to grace with grace hours and returns the move and item.
func inGrace(t *testing.T, ef *engineFixture, grace int) (Move, MoveItem) {
	t.Helper()
	m, _ := ef.start(t, grace, Actor{UserID: userMover}, "a")
	ef.drive(t, m)
	it := ef.items(t, m)["a"]
	if it.Phase != ItemGrace {
		t.Fatalf("setup: item is %s, want grace", it.Phase)
	}
	return m, it
}

func (ef *engineFixture) sweep(t *testing.T) {
	t.Helper()
	ef.svc.holds = func(string) bool { return true }
	defer func() { ef.svc.holds = func(string) bool { return false } }()
	if err := ef.svc.engine.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (ef *engineFixture) oldCopyGone(it MoveItem) bool {
	ai := ef.agent.items[it.ID]
	return ai != nil && ai.oldGone
}

// wantKept asserts a gate kept the old copy with reason and wrote its audit row.
func wantKept(t *testing.T, ef *engineFixture, m Move, it MoveItem, reason string) {
	t.Helper()
	got := ef.items(t, m)[it.Ref]
	if got.Phase != ItemKept || got.ErrorCode != reason {
		t.Fatalf("item = %s/%s (%s), want kept/%s", got.Phase, got.ErrorCode, got.ErrorDetail, reason)
	}
	if ef.oldCopyGone(it) {
		t.Fatal("the old copy was deleted although a gate failed")
	}
	if slices.Contains(ef.audit.actions(), AuditActionOldCopyDeleted) {
		t.Fatal("a deleted row was written for a kept copy")
	}
	found := false
	for _, e := range ef.audit.entries {
		if e.Action == AuditActionOldCopyKept && strings.Contains(e.Details, "reason="+reason) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no kept audit row with reason %s: %v", reason, ef.audit.actions())
	}
}

func TestDeleteRunsAfterEveryGateWithTheAuditRowFirst(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, it := inGrace(t, ef, 0)
	ef.sweep(t)
	got := ef.items(t, m)["a"]
	if got.Phase != ItemDone || !ef.oldCopyGone(it) {
		t.Fatalf("item = %s, old gone %v; want done", got.Phase, ef.oldCopyGone(it))
	}
	audited, deleted := ef.log.index("audit:"+AuditActionOldCopyDeleted), ef.log.index("delete:a")
	if audited < 0 || deleted < 0 || audited > deleted {
		t.Fatalf("audit row must precede the delete: %v", ef.log.all())
	}
	var row string
	for _, e := range ef.audit.entries {
		if e.Action == AuditActionOldCopyDeleted {
			if e.Severity != "warning" {
				t.Fatalf("severity %s", e.Severity)
			}
			row = e.Details
		}
	}
	if !strings.Contains(row, "manifest_sha256="+it.ManifestSHA256) || it.ManifestSHA256 == "" {
		t.Fatalf("audit row lacks the manifest digest: %q", row)
	}
	if st := ef.move(t, m.ID).State; st != MoveDone {
		t.Fatalf("move state = %s, want done", st)
	}
}

func TestGateG1ManifestMismatchKeepsTheCopy(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, it := inGrace(t, ef, 0)
	ef.agent.items[it.ID].sha = "something-else"
	ef.sweep(t)
	wantKept(t, ef, m, it, ItemReasonManifestMismatch)
}

func TestGateG2UnhealthyAtDeleteKeepsTheCopy(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, it := inGrace(t, ef, 0)
	ef.part.healthy["a"] = false
	ef.sweep(t)
	wantKept(t, ef, m, it, ItemReasonUnhealthy)
}

func TestGateG3PathsNotCommittedKeepsTheCopy(t *testing.T) {
	t.Run("allocation", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		m, it := inGrace(t, ef, 0)
		if err := ef.svc.store.RepointAllocation(context.Background(), envAgent, "a", newRoot+"/a", oldRoot+"/a"); err != nil {
			t.Fatal(err)
		}
		ef.sweep(t)
		wantKept(t, ef, m, it, ItemReasonPathsNotCommitted)
	})
	t.Run("participant", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		m, it := inGrace(t, ef, 0)
		ef.part.path["a"] = "/elsewhere/a"
		ef.sweep(t)
		wantKept(t, ef, m, it, ItemReasonPathsNotCommitted)
	})
}

func TestGateG4OldCopyChangedKeepsTheCopy(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, it := inGrace(t, ef, 0)
	ef.agent.fail["delete:a"] = refusal(ItemReasonOldCopyChanged)
	ef.sweep(t)
	got := ef.items(t, m)["a"]
	if got.Phase != ItemKept || got.ErrorCode != ItemReasonOldCopyChanged || ef.oldCopyGone(it) {
		t.Fatalf("item = %s/%s", got.Phase, got.ErrorCode)
	}
	if !slices.Contains(ef.audit.actions(), AuditActionOldCopyKept) {
		t.Fatal("no kept audit row")
	}
}

func TestGateG5InUseKeepsTheCopy(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, it := inGrace(t, ef, 0)
	ef.part.path["intruder"] = oldRoot + "/a/sub"
	ef.sweep(t)
	wantKept(t, ef, m, it, ItemReasonInUse)
}

func TestGateG6BackupFirstOnlyWithAPlan(t *testing.T) {
	t.Run("plan runs before the delete", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		ef.plans["a-0"] = "plan-a"
		m, _ := inGrace(t, ef, 0)
		ef.sweep(t)
		got := ef.items(t, m)["a"]
		if got.Phase != ItemDone || got.BackupRunID != "run-plan-a" {
			t.Fatalf("item = %s run %q", got.Phase, got.BackupRunID)
		}
		if b, d := ef.log.index("backup:plan-a"), ef.log.index("delete:a"); b < 0 || b > d {
			t.Fatalf("backup must run before the delete: %v", ef.log.all())
		}
	})
	t.Run("no plan, no backup", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		m, _ := inGrace(t, ef, 0)
		ef.sweep(t)
		if got := ef.items(t, m)["a"]; got.Phase != ItemDone || len(ef.runner.ran) != 0 {
			t.Fatalf("item = %s, backups %v", got.Phase, ef.runner.ran)
		}
	})
	t.Run("failed backup keeps the copy", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		ef.plans["a-0"] = "plan-a"
		ef.runner.status = "failure"
		m, it := inGrace(t, ef, 0)
		ef.sweep(t)
		wantKept(t, ef, m, it, ItemReasonBackupFailed)
	})
}

func TestGateG7GraceAndKeep(t *testing.T) {
	t.Run("24 h grace", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		m, it := inGrace(t, ef, 24)
		ef.clock.advance(23 * time.Hour)
		ef.sweep(t)
		if got := ef.items(t, m)["a"]; got.Phase != ItemGrace || ef.oldCopyGone(it) {
			t.Fatalf("at 23 h: %s, gone %v", got.Phase, ef.oldCopyGone(it))
		}
		ef.clock.advance(time.Hour)
		ef.sweep(t)
		if got := ef.items(t, m)["a"]; got.Phase != ItemDone || !ef.oldCopyGone(it) {
			t.Fatalf("at 24 h: %s", got.Phase)
		}
	})
	t.Run("0 h grace deletes right after the window", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		m, it := inGrace(t, ef, 0)
		ef.sweep(t)
		if got := ef.items(t, m)["a"]; got.Phase != ItemDone || !ef.oldCopyGone(it) {
			t.Fatalf("grace 0: %s", got.Phase)
		}
	})
	t.Run("keep cancels the delete", func(t *testing.T) {
		ef := newEngineFixture(t, "a")
		m, it := inGrace(t, ef, 0)
		kept, err := ef.svc.KeepItem(context.Background(), envAgent, m.ID, it.ID)
		if err != nil || kept.Phase != ItemKept || kept.ErrorCode != ItemReasonKeptByOperator {
			t.Fatalf("keep: %+v %v", kept, err)
		}
		ef.clock.advance(48 * time.Hour)
		ef.sweep(t)
		if got := ef.items(t, m)["a"]; got.Phase != ItemKept || ef.oldCopyGone(it) {
			t.Fatalf("a kept copy was deleted: %s", got.Phase)
		}
		if _, err := ef.svc.KeepItem(context.Background(), envAgent, m.ID, it.ID); !isRefusal(err, ErrDataRootItemNotKeepable) {
			t.Fatalf("keeping twice: %v", err)
		}
	})
}

func TestDeleteNowSkipsTheGraceButNotTheGates(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, it := inGrace(t, ef, 24)
	ef.part.path["intruder"] = oldRoot + "/a"
	if _, err := ef.svc.DeleteItemNow(context.Background(), envAgent, m.ID, it.ID, Actor{UserID: userMover}); err != nil {
		t.Fatalf("delete-now with the copy in use: %v", err)
	}
	ef.svc.engine.wg.Wait()
	if got := ef.items(t, m)["a"]; ef.oldCopyGone(it) || got.Phase != ItemKept || got.ErrorCode != ItemReasonInUse {
		t.Fatalf("deleted while in use: %s/%s", got.Phase, got.ErrorCode)
	}
	delete(ef.part.path, "intruder")
	if _, err := ef.svc.DeleteItemNow(context.Background(), envAgent, m.ID, it.ID, Actor{UserID: "operator"}); err != nil {
		t.Fatalf("delete-now of the kept copy: %v", err)
	}
	ef.svc.engine.wg.Wait()
	if done := ef.items(t, m)["a"]; done.Phase != ItemDone || !ef.oldCopyGone(it) {
		t.Fatalf("delete-now of the kept copy: %s", done.Phase)
	}
	if u := ef.audit.users[len(ef.audit.users)-1]; u != "operator" {
		t.Fatalf("delete audited as %q, want the operator", u)
	}
}

func TestNoDeleteWithoutItsAuditRow(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, it := inGrace(t, ef, 0)
	ef.audit.fail = errors.New("audit db down")
	ef.sweep(t)
	if got := ef.items(t, m)["a"]; got.Phase != ItemGrace || ef.oldCopyGone(it) {
		t.Fatalf("deleted without an audit row: %s", got.Phase)
	}
}
