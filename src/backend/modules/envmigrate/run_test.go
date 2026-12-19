// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

func indexOf(log []string, entry string) int { return slices.Index(log, entry) }

func TestRunMovesAStackInOrderAndVerifies(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data", "8080/tcp")
	f := newFixture(t, w)
	m := f.run(t, f.plan(t, PlanRequest{}))

	if m.Status != StatusDone {
		t.Fatalf("status = %s (%s); want done", m.Status, m.LastError)
	}
	it := itemFor(m, "web")
	if it.Status != ItemDone || len(it.Verify.Volumes) != 1 || !it.Verify.Volumes[0].OK || it.DstFiles != 3 {
		t.Fatalf("item = %+v; want done with a matching volume check", it)
	}
	order := []string{"maint-on:src", "pull:dst:nginx:1", "stop:src:web", "create:dst:web_data", "copy:web_data", "rehome:dst:web", "up:dst:web", "maint-off:src"}
	last := -1
	for _, step := range order {
		i := indexOf(w.log, step)
		if i <= last {
			t.Fatalf("step %q out of order in %v", step, w.log)
		}
		last = i
	}
	if w.stacks["web"].env != "dst" || !w.stacks["web"].running["dst"] {
		t.Fatal("the stack must be recorded in and running on the target")
	}
	if w.volumes["dst"]["web_data"].labels[MigrationLabel] != m.ID {
		t.Fatal("the target volume must carry the migration label")
	}
	if w.volumes["src"]["web_data"] == nil || !w.stacks["web"].deployed["src"] {
		t.Fatal("the source volume and containers must survive until commit")
	}
}

// TestFailureAtEachStepRollsBackToARunningSource is the state machine's floor: whatever step fails,
// the stack ends recorded in and running on the source.
func TestFailureAtEachStepRollsBackToARunningSource(t *testing.T) {
	cases := map[string]func(w *world){
		"stop":     func(w *world) { w.fail["stop:src:web"] = errors.New("stop failed") },
		"copy":     func(w *world) { w.fail["copy:web_data"] = errors.New("copy failed") },
		"rehome":   func(w *world) { w.fail["rehome:dst:web"] = errors.New("rehome failed") },
		"up":       func(w *world) { w.fail["up:dst:web"] = errors.New("up failed") },
		"verify":   func(w *world) { w.unhealthy["web"] = true },
		"mismatch": func(w *world) { w.mismatch["web_data"] = true },
	}
	for name, inject := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.addStack("web", "web_data", "8080/tcp")
			f := newFixture(t, w)
			p := f.plan(t, PlanRequest{})
			inject(w)
			m := f.run(t, p)
			it := itemFor(m, "web")
			if it.Status != ItemRolledBack || it.Error == "" {
				t.Fatalf("item = %+v; want rolled_back with the cause kept", it)
			}
			if w.stacks["web"].env != "src" || !w.stacks["web"].running["src"] {
				t.Fatalf("after a %s failure the stack is in %s, running on src %v; want back on a running source", name, w.stacks["web"].env, w.stacks["web"].running["src"])
			}
			if w.stacks["web"].running["dst"] {
				t.Fatal("the target copy must be stopped after a rollback")
			}
			if m.Status != StatusRolledBack {
				t.Fatalf("status = %s; want rolled_back", m.Status)
			}
			if w.maintIn["src"] || w.maintIn["dst"] {
				t.Fatal("maintenance must end with the run")
			}
		})
	}
}

func TestVerificationMismatchWithoutAutoRollbackLeavesTheItemFailed(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	off := false
	p := f.plan(t, PlanRequest{AutoRollback: &off})
	w.mismatch["web_data"] = true
	m := f.run(t, p)
	it := itemFor(m, "web")
	if it.Status != ItemFailed || !strings.Contains(it.Error, "verification failed") || m.Status != StatusFailed {
		t.Fatalf("item %+v, status %s; want failed on the verification", it, m.Status)
	}
	if indexOf(w.log, "rehome:dst:web") >= 0 {
		t.Fatal("a failed data check must stop before the rehome")
	}
}

func TestANonEmptyTargetVolumeIsRefusedNeverOverwritten(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	p := f.plan(t, PlanRequest{})
	// The volume appears after the plan, so only the run's own check can catch it.
	w.volumes["dst"]["web_data"] = &fakeVol{files: 9, bytes: 99, labels: map[string]string{}}
	m := f.run(t, p)
	if it := itemFor(m, "web"); it.Status != ItemRolledBack || !strings.Contains(it.Error, "not empty") {
		t.Fatalf("item = %+v; want rolled back because the target is not empty", it)
	}
	if v := w.volumes["dst"]["web_data"]; v.files != 9 || v.bytes != 99 {
		t.Fatalf("the existing target volume was changed to %d files, %d bytes", v.files, v.bytes)
	}
	if indexOf(w.log, "copy:web_data") >= 0 {
		t.Fatal("nothing may be copied into a non-empty target")
	}
}

func TestResumeEmptiesOnlyThisMigrationsVolumes(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.addStack("api", "api_data")
	f := newFixture(t, w)
	ctx := context.Background()
	p := f.plan(t, PlanRequest{})
	if _, err := f.svc.Start(ctx, f.admin, p.ID); err != nil {
		t.Fatal(err)
	}
	// A crash mid-copy: web was stopped and half-copied into a volume this migration created.
	w.stacks["web"].running["src"] = false
	w.volumes["dst"]["web_data"] = &fakeVol{files: 1, bytes: 10, labels: map[string]string{MigrationLabel: p.ID}}
	w.volumes["dst"]["unrelated"] = &fakeVol{files: 5, bytes: 50, labels: map[string]string{MigrationLabel: "other-run"}}
	it := itemFor(p, "web")
	it.Status, it.Verify.Stopped = ItemCopying, true
	if err := f.svc.d.Store.saveItem(ctx, &it, p.ID, ""); err != nil {
		t.Fatal(err)
	}

	f.svc.drive(ctx, p.ID)
	m, err := f.svc.d.Store.get(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if indexOf(w.log, "empty:dst:web_data") < 0 {
		t.Fatalf("the half-copied migration volume must be emptied first: %v", w.log)
	}
	for _, entry := range w.log {
		if strings.HasPrefix(entry, "empty:") && entry != "empty:dst:web_data" {
			t.Fatalf("resume emptied %s, which this migration did not create", entry)
		}
	}
	if w.volumes["dst"]["unrelated"].files != 5 {
		t.Fatal("another migration's volume was touched")
	}
	if m.Status != StatusDone || itemFor(m, "web").DstFiles != 3 {
		t.Fatalf("status %s, web %+v; want the resumed copy complete", m.Status, itemFor(m, "web"))
	}
}

func TestStartRechecksPermissionsAtBothEnvironments(t *testing.T) {
	for _, env := range []string{"src", "dst"} {
		w := newWorld()
		w.addStack("web", "web_data")
		f := newFixture(t, w)
		p := f.plan(t, PlanRequest{})
		w.deny[env+"|stacks.manage"] = true
		if _, err := f.svc.Start(context.Background(), f.admin, p.ID); !errors.Is(err, ErrForbidden) {
			t.Fatalf("Start without stacks.manage at %s = %v; want ErrForbidden", env, err)
		}
	}
}

func TestManualRollbackCommitAndCancel(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.addStack("api", "api_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	if _, err := f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(m, "api").ID, false); !errors.Is(err, ErrConfirm) {
		t.Fatalf("an unconfirmed rollback = %v; want ErrConfirm", err)
	}
	if _, err := f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(m, "api").ID, true); err != nil {
		t.Fatal(err)
	}
	if w.stacks["api"].env != "src" || !w.stacks["api"].running["src"] {
		t.Fatal("a manual rollback must bring the stack back on the source")
	}

	if _, err := f.svc.CommitVolumes(ctx, f.admin, m.ID, "Old host"); !errors.Is(err, ErrWrongState) {
		t.Fatalf("volumes before containers = %v; want ErrWrongState", err)
	}
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, false); !errors.Is(err, ErrConfirm) {
		t.Fatalf("an unconfirmed commit = %v; want ErrConfirm", err)
	}
	res, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true)
	if err != nil || res.Removed != 1 || len(res.Failed) != 0 {
		t.Fatalf("CommitContainers = %+v, %v; want web's one container removed", res, err)
	}
	if w.stacks["web"].deployed["src"] || !w.stacks["api"].deployed["src"] {
		t.Fatal("only the moved stack's source containers may be removed")
	}
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); !errors.Is(err, ErrWrongState) {
		t.Fatalf("cancel after commit = %v; want ErrWrongState", err)
	}
	if _, err := f.svc.CommitVolumes(ctx, f.admin, m.ID, "old host"); !errors.Is(err, ErrConfirmName) {
		t.Fatalf("a mistyped name = %v; want ErrConfirmName", err)
	}
	if _, err := f.svc.CommitVolumes(ctx, f.admin, m.ID, "Old host"); err != nil {
		t.Fatal(err)
	}
	if w.volumes["src"]["web_data"] != nil || w.volumes["src"]["api_data"] == nil {
		t.Fatal("only the moved stack's source volume may be removed")
	}
}

// TestCancellingAFinishedRunRollsItBackThroughTheWorker cancels a run that already ended (done, with
// finished_at set) and lets the leader's tick pick it up, the path a real cancel takes.
func TestCancellingAFinishedRunRollsItBackThroughTheWorker(t *testing.T) {
	for _, status := range []string{StatusDone, StatusFailed} {
		t.Run(status, func(t *testing.T) {
			w := newWorld()
			w.addStack("web", "web_data")
			f := newFixture(t, w)
			ctx := context.Background()
			m := f.run(t, f.plan(t, PlanRequest{}))
			if status == StatusFailed {
				if _, err := f.svc.d.Store.setStatus(ctx, m.ID, StatusFailed); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := f.svc.Cancel(ctx, f.admin, m.ID, false); !errors.Is(err, ErrConfirm) {
				t.Fatalf("an unconfirmed cancel = %v; want ErrConfirm", err)
			}
			if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); err != nil {
				t.Fatal(err)
			}
			f.svc.Tick(ctx, ctx)
			f.svc.Wait()
			got, err := f.svc.d.Store.get(ctx, m.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != StatusCancelled || got.FinishedAt == "" || itemFor(got, "web").Status != ItemRolledBack {
				t.Fatalf("after cancel: %s (finished %q), web %+v", got.Status, got.FinishedAt, itemFor(got, "web"))
			}
			if w.stacks["web"].env != "src" || !w.stacks["web"].running["src"] || w.stacks["web"].running["dst"] {
				t.Fatal("cancel must leave the stack running on the source only")
			}
			if w.policies["src"]["web-1"].Name != "unless-stopped" {
				t.Fatalf("the source restart policy is %q after the cancel; want it restored", w.policies["src"]["web-1"].Name)
			}
			if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); !errors.Is(err, ErrWrongState) {
				t.Fatalf("commit after cancel = %v; want ErrWrongState", err)
			}
			if len(w.held) != 0 {
				t.Fatalf("stacks still held after the cancel: %v", w.held)
			}
		})
	}
}

func TestTheGroupIsHeldFromStopToStartAndReleased(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	m := f.run(t, f.plan(t, PlanRequest{}))
	if m.Status != StatusDone {
		t.Fatalf("status %s", m.Status)
	}
	if got := w.heldDuringCopy["web_data"]; len(got) != 1 || got[0] != "web" {
		t.Fatalf("held during the copy = %v; want web", got)
	}
	if indexOf(w.log, "hold:web") > indexOf(w.log, "stop:src:web") || indexOf(w.log, "release:web") < indexOf(w.log, "up:dst:web") {
		t.Fatalf("the hold must cover stop through start: %v", w.log)
	}
	if len(w.held) != 0 {
		t.Fatal("the stack must be released after the move")
	}

	busy := newWorld()
	busy.addStack("web", "web_data")
	fb := newFixture(t, busy)
	p := fb.plan(t, PlanRequest{})
	busy.fail["hold:web"] = errors.New("a deploy of this stack is running")
	got := fb.run(t, p)
	if it := itemFor(got, "web"); it.Status != ItemRolledBack || !strings.Contains(it.Error, "deploy") {
		t.Fatalf("item = %+v; want rolled back naming the running deploy", it)
	}
	if indexOf(busy.log, "stop:src:web") >= 0 {
		t.Fatal("nothing may stop while the stack could not be held")
	}
}

func TestSourceRestartPoliciesAreDisabledAndRestoredOnRollback(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	f.run(t, f.plan(t, PlanRequest{}))
	if w.policies["src"]["web-1"].Name != "no" {
		t.Fatalf("the old copy's restart policy is %q after the move; want no", w.policies["src"]["web-1"].Name)
	}

	w2 := newWorld()
	w2.addStack("web", "web_data")
	f2 := newFixture(t, w2)
	p := f2.plan(t, PlanRequest{})
	w2.fail["up:dst:web"] = errors.New("up failed")
	f2.run(t, p)
	restored, started := indexOf(w2.log, "restart:src:web-1=unless-stopped"), indexOf(w2.log, "up:src:web")
	if restored < 0 || started < 0 || restored > started {
		t.Fatalf("the policy must be restored before the old copy starts: %v", w2.log)
	}
}

func TestRollbackNeverStartsTheOldCopyWhenTheNewOneCannotStop(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	p := f.plan(t, PlanRequest{})
	w.unhealthy["web"] = true
	w.fail["stop:dst:web"] = errors.New("daemon not responding")
	m := f.run(t, p)
	it := itemFor(m, "web")
	if it.Status != ItemFailed || !strings.Contains(it.Error, "not started on the old one") {
		t.Fatalf("item = %+v; want failed, both hosts at risk", it)
	}
	if w.stacks["web"].running["src"] || indexOf(w.log, "up:src:web") >= 0 {
		t.Fatal("the old copy was started while the new one still ran")
	}
}

func TestCommitIsRefusedWhileASourceContainerRunsAndVerifiesRemoval(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	w.stacks["web"].running["src"] = true
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); !errors.Is(err, ErrSourceRunning) {
		t.Fatalf("commit with a running old copy = %v; want ErrSourceRunning", err)
	}
	if indexOf(w.log, "rm:src:web-1") >= 0 {
		t.Fatal("nothing may be removed while an old copy runs")
	}
	w.stacks["web"].running["src"] = false

	w.sticky["web-1"] = true
	res, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true)
	if !errors.Is(err, ErrCommitIncomplete) || len(res.Failed) != 1 || res.Removed != 0 {
		t.Fatalf("commit that removed nothing = %+v, %v; want ErrCommitIncomplete with web failed", res, err)
	}
	got, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CommittedContainers != "" || itemFor(got, "web").Verify.CommitError == "" {
		t.Fatalf("committed=%q, web %+v; want not committed and the row's reason kept", got.CommittedContainers, itemFor(got, "web").Verify)
	}
	if err := f.svc.RetireCheck(ctx, f.admin, m.ID); !errors.Is(err, ErrRetireBlocked) {
		t.Fatalf("retire before the commit = %v; want ErrRetireBlocked", err)
	}

	w.sticky["web-1"] = false
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); err != nil {
		t.Fatal(err)
	}
	if audits := w.audited("envmigrate.committed_containers"); len(audits) != 3 {
		t.Fatalf("audit rows = %v; want the refusal, the incomplete attempt and the commit", audits)
	}
	if err := f.svc.RetireCheck(ctx, f.admin, m.ID); err != nil {
		t.Fatalf("retire after a full commit = %v", err)
	}
}

// TestAPartialCommitLocksOutCancelAndRollbackOfWhatItRemoved is the review's blocker: a commit that
// removed one old copy and failed on another must not let a cancel or rollback remove the new copy of
// the item whose old copy is gone.
func TestAPartialCommitLocksOutCancelAndRollbackOfWhatItRemoved(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "cache", Image: "redis:7", Running: true, Labels: map[string]string{}}}
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))
	// Docker refuses web's removal, so web's old copy stays whole; c1's removal succeeds.
	w.fail["rm:src:web-1"] = errors.New("device or resource busy")

	res, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true)
	if !errors.Is(err, ErrCommitIncomplete) || res.Removed != 1 {
		t.Fatalf("partial commit = %+v, %v; want c1 removed and web left", res, err)
	}
	got, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !itemFor(got, "c1").Verify.SourceRemoved || itemFor(got, "web").Verify.SourceRemoved || got.CommittedContainers != "" {
		t.Fatalf("c1 %+v, web %+v, committed %q; want only c1 marked and the step not committed",
			itemFor(got, "c1").Verify, itemFor(got, "web").Verify, got.CommittedContainers)
	}
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); !errors.Is(err, ErrSourceRemoved) || !strings.Contains(err.Error(), "c1") {
		t.Fatalf("cancel after a partial commit = %v; want ErrSourceRemoved naming c1", err)
	}
	if _, err := f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(got, "c1").ID, true); !errors.Is(err, ErrSourceRemoved) {
		t.Fatalf("rollback of c1 = %v; want ErrSourceRemoved", err)
	}
	moved := false
	for _, c := range w.extra["dst"] {
		moved = moved || c.ID == "c1-moved"
	}
	if !moved || indexOf(w.log, "rm:dst:c1-moved") >= 0 {
		t.Fatal("the new copy of c1 was removed although its old copy is gone")
	}
	// web's old copy is still whole, so it may still be rolled back on its own.
	delete(w.fail, "rm:src:web-1")
	if _, err := f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(got, "web").ID, true); err != nil {
		t.Fatalf("rollback of the untouched web = %v", err)
	}
}

// TestACrashAfterOneRemovalKeepsTheMarksAndFreesTheLockAtRestart: the old host goes away right after
// the first removal, before the commit's own re-read; a later restart of this node finds the lock the
// dead process held.
func TestACrashAfterOneRemovalKeepsTheMarksAndFreesTheLockAtRestart(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	w.breakAfterRemove = true
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); err == nil {
		t.Fatal("the commit succeeded although the old host went away")
	}
	got, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !itemFor(got, "web").Verify.SourceRemoved {
		t.Fatal("the removal that happened before the failure is not recorded on the item")
	}
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); !errors.Is(err, ErrSourceRemoved) {
		t.Fatalf("cancel after the crash = %v; want ErrSourceRemoved", err)
	}

	// A process of this node that died holding the lock: same node id, another boot id.
	dead := NewService(f.svc.d)
	if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, dead.lockToken(), dead.d.OpLockStale); err != nil || !ok {
		t.Fatalf("the dead process's lock = %v, %v", ok, err)
	}
	// Another node's live lock must survive the restart.
	other := NewService(f.svc.d)
	other.d.NodeID = "node-b"
	if ok, err := f.svc.d.Store.lockOp(ctx, "elsewhere", other.lockToken(), other.d.OpLockStale); err != nil || ok {
		t.Fatalf("locking a missing migration = %v, %v", ok, err)
	}

	restarted := NewService(f.svc.d)
	restarted.ReleaseOrphanLocks(ctx)
	got, err = f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !itemFor(got, "web").Verify.SourceRemoved {
		t.Fatal("releasing the orphaned lock dropped the item's mark")
	}
	if _, err := restarted.Cancel(ctx, f.admin, m.ID, true); !errors.Is(err, ErrSourceRemoved) {
		t.Fatalf("cancel after the restart = %v; want ErrSourceRemoved", err)
	}
	w.breakAfterRemove = false
	delete(w.fail, "inventory:src")
	if _, err := restarted.CommitContainers(ctx, f.admin, m.ID, true); err != nil {
		t.Fatalf("finishing the commit after the restart = %v", err)
	}

	// A live lock of another node is not released by this node's restart; a stale one is taken over.
	otherToken := other.lockToken()
	if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, otherToken, other.d.OpLockStale); err != nil || !ok {
		t.Fatalf("node-b's lock = %v, %v", ok, err)
	}
	NewService(f.svc.d).ReleaseOrphanLocks(ctx)
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); !errors.Is(err, ErrWrongState) && !errors.Is(err, ErrOpBusy) && !errors.Is(err, ErrSourceRemoved) {
		t.Fatalf("cancel = %v", err)
	}
	if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, f.svc.lockToken(), f.svc.d.OpLockStale); err != nil || ok {
		t.Fatalf("taking node-b's live lock = %v, %v; want refused", ok, err)
	}
	ageLock(t, f, m.ID, 3600)
	if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, f.svc.lockToken(), f.svc.d.OpLockStale); err != nil || !ok {
		t.Fatalf("taking over a lock without a heartbeat = %v, %v; want taken", ok, err)
	}
}

func TestAStackStartedAgainBehindTheStopIsNotCopied(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	p := f.plan(t, PlanRequest{})
	w.restartedBehindStop["web"] = true
	m := f.run(t, p)
	it := itemFor(m, "web")
	if it.Status != ItemRolledBack || !strings.Contains(it.Error, "still running") {
		t.Fatalf("item = %+v; want rolled back because the old copy still ran", it)
	}
	if indexOf(w.log, "copy:web_data") >= 0 || indexOf(w.log, "rehome:dst:web") >= 0 {
		t.Fatalf("live data was copied or switched: %v", w.log)
	}
	if w.stacks["web"].env != "src" || !w.stacks["web"].running["src"] {
		t.Fatal("the old copy must keep running")
	}
}

func TestRollbackLeavesTheNewCopyWhenTheOldOneIsGone(t *testing.T) {
	w := newWorld()
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "cache", Image: "redis:7", Running: true, Labels: map[string]string{}}}
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))
	w.extra["src"] = nil // removed by hand on the old host
	if _, err := f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(m, "c1").ID, true); !errors.Is(err, ErrSourceGone) {
		t.Fatalf("rollback with the old copy gone = %v; want ErrSourceGone", err)
	}
	if indexOf(w.log, "rm:dst:c1-moved") >= 0 {
		t.Fatal("the only remaining copy was removed")
	}
}

func TestCancelAndRollbackWaitForAnInFlightCommit(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))
	token := f.svc.lockToken()
	if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, token, f.svc.d.OpLockStale); err != nil || !ok {
		t.Fatalf("taking the commit's lock = %v, %v", ok, err)
	}
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); !errors.Is(err, ErrOpBusy) {
		t.Fatalf("cancel during a commit = %v; want ErrOpBusy", err)
	}
	if _, err := f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(m, "web").ID, true); !errors.Is(err, ErrOpBusy) {
		t.Fatalf("rollback during a commit = %v; want ErrOpBusy", err)
	}
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); !errors.Is(err, ErrOpBusy) {
		t.Fatalf("a second commit during a commit = %v; want ErrOpBusy", err)
	}
	// The commit removed something and released the lock in the same statement: cancel stays refused
	// even though no item row was read in between.
	if err := f.svc.d.Store.unlockOp(ctx, m.ID, token, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); err == nil {
		t.Fatal("cancel after a commit removed something was accepted")
	}
	got, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status == StatusCancelled {
		t.Fatal("the migration was cancelled after its old copy was touched")
	}
}

func TestRetireIsBlockedWhileAnItemRolledBack(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.addStack("api", "api_data")
	f := newFixture(t, w)
	ctx := context.Background()
	p := f.plan(t, PlanRequest{})
	w.fail["up:dst:api"] = errors.New("up failed")
	m := f.run(t, p)
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RetireCheck(ctx, f.admin, m.ID); !errors.Is(err, ErrRetireBlocked) || !strings.Contains(err.Error(), "api") {
		t.Fatalf("retire with api rolled back = %v; want ErrRetireBlocked naming api", err)
	}
}

func TestSecretCopyAndStandaloneContainerMove(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.secretUses = []secrets.StackSecretUse{{SecretID: "s1", Name: "SMTP", Scope: secrets.ScopeEnvironment, EnvironmentID: "src", StackID: "stk-web"}}
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "cache", Image: "redis:7", Running: true, Labels: map[string]string{}}}
	f := newFixture(t, w)
	m := f.run(t, f.plan(t, PlanRequest{}))
	if m.Status != StatusDone || len(w.copiedSecs) != 1 || itemFor(m, "s1").Verify.CopiedID != "copy-s1" {
		t.Fatalf("status %s, copies %v; want the secret copied", m.Status, w.copiedSecs)
	}
	if indexOf(w.log, "move:c1") < 0 || itemFor(m, "c1").Status != ItemDone {
		t.Fatalf("the standalone container must move: %v", w.log)
	}
	if audits := w.audited("envmigrate.secret_copied"); len(audits) != 1 || strings.Contains(audits[0], "s1") {
		t.Fatalf("secret audit = %v; want one row naming SMTP, never the id or a value", audits)
	}
	if w.policies["src"]["c1"].Name != "no" {
		t.Fatalf("the moved container's old copy keeps restart policy %q; want no", w.policies["src"]["c1"].Name)
	}
}

func TestAFailedContainerMoveStartsTheSourceAgain(t *testing.T) {
	w := newWorld()
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "cache", Image: "redis:7", Running: true, Labels: map[string]string{}}}
	f := newFixture(t, w)
	p := f.plan(t, PlanRequest{})
	w.fail["move:c1"] = errors.New("transfer failed")
	m := f.run(t, p)
	if itemFor(m, "c1").Status != ItemRolledBack || indexOf(w.log, "start:src:c1") < 0 {
		t.Fatalf("item %+v, log %v; want the source container started again", itemFor(m, "c1"), w.log)
	}
}

func TestMaintenanceIsLeftAsItWasFound(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.maintIn["dst"] = true
	f := newFixture(t, w)
	f.run(t, f.plan(t, PlanRequest{}))
	if !w.maintIn["dst"] {
		t.Fatal("a maintenance the operator started must not be ended by the run")
	}
	if w.maintIn["src"] || indexOf(w.log, "maint-on:src") < 0 {
		t.Fatal("the run must enter and leave maintenance on the source")
	}
}
