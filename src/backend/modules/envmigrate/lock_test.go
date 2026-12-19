// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

// ageLock moves a lock's last heartbeat back by seconds on the database clock, as if its holder had
// stopped beating that long ago.
func ageLock(t *testing.T, f *fixture, id string, seconds int) {
	t.Helper()
	if _, err := f.svc.d.DB.Exec(`UPDATE env_migrations SET op_lock_beat = op_lock_beat - ? WHERE id = ?`, seconds, id); err != nil {
		t.Fatal(err)
	}
}

// nodeB is a second cluster node sharing the database, with a clock an hour ahead of node-a's.
func nodeB(f *fixture) *Service {
	other := NewService(f.svc.d)
	other.d.NodeID = "node-b"
	other.d.Now = func() time.Time { return time.Now().Add(time.Hour) }
	return other
}

func TestTwoOwnersRacingForTheLockOnlyOneWins(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	_, release, err := f.svc.acquireOp(ctx, m.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A second step of the same process, and a node whose clock runs an hour ahead, are both refused:
	// the holder beat a moment ago by the database clock, whatever the nodes' own clocks say.
	if _, _, err := f.svc.acquireOp(ctx, m.ID, nil); !errors.Is(err, ErrOpBusy) {
		t.Fatalf("a second step of this node = %v; want ErrOpBusy", err)
	}
	if _, _, err := nodeB(f).acquireOp(ctx, m.ID, nil); !errors.Is(err, ErrOpBusy) {
		t.Fatalf("node-b with a clock an hour ahead = %v; want ErrOpBusy", err)
	}
	if _, err := nodeB(f).CommitContainers(ctx, f.admin, m.ID, true); !errors.Is(err, ErrOpBusy) {
		t.Fatalf("node-b's commit while node-a holds the lock = %v; want ErrOpBusy", err)
	}
	if indexOf(w.log, "rm:src:web-1") >= 0 {
		t.Fatal("the refused commit removed something")
	}
	release()
	if _, _, err := nodeB(f).acquireOp(ctx, m.ID, nil); err != nil {
		t.Fatalf("node-b after the release = %v; want the lock", err)
	}
}

func TestAStaleTakeoverSurvivesTheOldOwnersRelease(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	_, releaseA, err := f.svc.acquireOp(ctx, m.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	ageLock(t, f, m.ID, 3600)
	b := nodeB(f)
	bctx, releaseB, err := b.acquireOp(ctx, m.ID, nil)
	if err != nil {
		t.Fatalf("taking over a lock silent for an hour = %v", err)
	}
	tokenB := leaseFrom(bctx).token

	releaseA()
	if owns, err := f.svc.d.Store.ownsOp(ctx, m.ID, tokenB); err != nil || !owns {
		t.Fatalf("node-b's lock after node-a's release = %v, %v; want still held", owns, err)
	}
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); !errors.Is(err, ErrOpBusy) {
		t.Fatalf("cancel while node-b holds the lock = %v; want ErrOpBusy", err)
	}
	if err := f.svc.d.Store.unlockOp(ctx, m.ID, "node-a:gone|x", false); !errors.Is(err, ErrLockLost) {
		t.Fatalf("a release with a foreign token = %v; want ErrLockLost", err)
	}
	it := itemFor(m, "web")
	it.Error = "written by the old owner"
	if err := f.svc.d.Store.saveItem(ctx, &it, m.ID, "node-a:gone|x"); !errors.Is(err, ErrLockLost) {
		t.Fatalf("an item save with a foreign token = %v; want ErrLockLost", err)
	}
	if err := f.svc.d.Store.markCommitted(ctx, m.ID, "node-a:gone|x", "committed_containers", "now"); !errors.Is(err, ErrLockLost) {
		t.Fatalf("a commit stamp with a foreign token = %v; want ErrLockLost", err)
	}
	after, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if itemFor(after, "web").Error != "" || after.CommittedContainers != "" {
		t.Fatal("a write with a foreign token landed")
	}
	releaseB()
	if owns, err := f.svc.d.Store.ownsOp(ctx, m.ID, tokenB); err != nil || owns {
		t.Fatalf("node-b's own release = %v, %v; want freed", owns, err)
	}
}

func TestACommitStopsAtTheNextRemovalAfterLosingTheLock(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.addStack("api", "api_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	b := nodeB(f)
	tokenB := b.lockToken()
	stolen := false
	w.afterRemove = func() {
		if stolen {
			return
		}
		stolen = true
		ageLock(t, f, m.ID, 3600)
		if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, tokenB, b.d.OpLockStale); err != nil || !ok {
			t.Errorf("node-b's takeover = %v, %v", ok, err)
		}
	}
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); !errors.Is(err, ErrLockLost) {
		t.Fatalf("a commit that lost its lock = %v; want ErrLockLost", err)
	}
	removed := 0
	for _, entry := range w.log {
		if strings.HasPrefix(entry, "rm:src:") {
			removed++
		}
	}
	if removed != 1 {
		t.Fatalf("removals on the old host = %d (%v); want 1, the step must stop at the next one", removed, w.log)
	}
	got, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CommittedContainers != "" {
		t.Fatal("the commit was recorded although the lock was lost")
	}
	if owns, err := f.svc.d.Store.ownsOp(ctx, m.ID, tokenB); err != nil || !owns {
		t.Fatalf("node-b's lock after node-a stopped = %v, %v; want still held", owns, err)
	}
	if !strings.Contains(strings.Join(w.audits, "\n"), "lock lost") {
		t.Fatalf("the stop is not audited: %v", w.audits)
	}
}

func TestACommitThatLosesTheLockAfterItsLastRemovalRecordsNothing(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	b := nodeB(f)
	w.afterRemove = func() {
		ageLock(t, f, m.ID, 3600)
		if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, b.lockToken(), b.d.OpLockStale); err != nil || !ok {
			t.Errorf("node-b's takeover = %v, %v", ok, err)
		}
	}
	if _, err := f.svc.CommitContainers(ctx, f.admin, m.ID, true); !errors.Is(err, ErrLockLost) {
		t.Fatalf("a commit that lost its lock after the last removal = %v; want ErrLockLost", err)
	}
	got, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CommittedContainers != "" {
		t.Fatal("the commit was recorded although the lock was lost")
	}
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); err == nil {
		t.Fatal("cancel was accepted after the old host was touched")
	}
}

func TestAManualRollbackIsBusyWhileTheCancelRollsTheItemBack(t *testing.T) {
	w := newWorld()
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "cache", Image: "redis:7", Running: true, Labels: map[string]string{}}}
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))
	if _, err := f.svc.Cancel(ctx, f.admin, m.ID, true); err != nil {
		t.Fatal(err)
	}
	var manual error
	tried := false
	w.afterRemove = func() {
		if tried {
			return
		}
		tried = true
		// The cancel's rollback just removed the new copy and has not recorded it yet.
		_, manual = f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(m, "c1").ID, true)
	}
	f.svc.Tick(ctx, ctx)
	f.svc.Wait()
	if !tried || !errors.Is(manual, ErrOpBusy) {
		t.Fatalf("a manual rollback during the cancel's rollback = %v (tried %v); want ErrOpBusy", manual, tried)
	}
	got, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	it := itemFor(got, "c1")
	if got.Status != StatusCancelled || it.Status != ItemRolledBack || it.Error != "cancelled" {
		t.Fatalf("after the cancel: %s, c1 %+v; want cancelled and rolled back by the cancel", got.Status, it)
	}
	starts := 0
	for _, entry := range w.log {
		if entry == "start:src:c1" {
			starts++
		}
	}
	if starts != 1 {
		t.Fatalf("the old copy was started %d times: %v", starts, w.log)
	}
}

func TestARollbackDoesNotStartTheOldCopyAfterLosingTheLock(t *testing.T) {
	w := newWorld()
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "cache", Image: "redis:7", Running: true, Labels: map[string]string{}}}
	f := newFixture(t, w)
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	b := nodeB(f)
	w.afterRemove = func() {
		ageLock(t, f, m.ID, 3600)
		if ok, err := f.svc.d.Store.lockOp(ctx, m.ID, b.lockToken(), b.d.OpLockStale); err != nil || !ok {
			t.Errorf("node-b's takeover = %v, %v", ok, err)
		}
	}
	if _, err := f.svc.RollbackItem(ctx, f.admin, m.ID, itemFor(m, "c1").ID, true); !errors.Is(err, ErrLockLost) {
		t.Fatalf("a rollback that lost its lock = %v; want ErrLockLost", err)
	}
	if indexOf(w.log, "start:src:c1") >= 0 {
		t.Fatalf("the old copy was started after the lock was lost: %v", w.log)
	}
}

func TestAHeartbeatThatDoesNotLandMarksTheLeaseLost(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w, func(d *Deps) { d.OpHeartbeat = 5 * time.Millisecond })
	ctx := context.Background()
	m := f.run(t, f.plan(t, PlanRequest{}))

	lctx, release, err := f.svc.acquireOp(ctx, m.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	l := leaseFrom(lctx)
	time.Sleep(20 * time.Millisecond)
	if l.lost.Load() {
		t.Fatal("a lease whose heartbeats land was marked lost")
	}
	if _, err := f.svc.d.DB.Exec(`UPDATE env_migrations SET op_lock = 'node-b:x|y' WHERE id = ?`, m.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !l.lost.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !l.lost.Load() {
		t.Fatal("the heartbeat did not mark the lease lost after it stopped landing")
	}
}

func TestARunningDataRootMoveBlocksThePlanAndTheStart(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.addStack("api", "api_data")
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "cache", Image: "redis:7", Running: true, Labels: map[string]string{}}}
	f := newFixture(t, w)
	ctx := context.Background()

	w.dataRootMoving = []dr.Workload{{Kind: "stack", Ref: "stk-web", Name: "web"}, {Kind: "container", Ref: "cache", Name: "cache"}}
	p := f.plan(t, PlanRequest{})
	subjects := map[string]bool{}
	for _, fd := range p.Plan.Findings {
		if fd.Code == FindingDataRootMove && fd.Severity == SeverityBlocking {
			subjects[fd.Subject] = true
		}
	}
	if !subjects["web"] || !subjects["cache"] || subjects["api"] {
		t.Fatalf("data-root findings = %v; want web and cache blocked, api free", subjects)
	}
	if _, err := f.svc.Start(ctx, f.admin, p.ID); !errors.Is(err, ErrBlocked) {
		t.Fatalf("start of the blocked plan = %v; want ErrBlocked", err)
	}

	// A move that begins after the plan still stops the start.
	w.dataRootMoving = nil
	clean := f.plan(t, PlanRequest{})
	w.dataRootMoving = []dr.Workload{{Kind: "stack", Ref: "stk-api", Name: "api"}}
	if _, err := f.svc.Start(ctx, f.admin, clean.ID); !errors.Is(err, ErrDataRootMove) || !strings.Contains(err.Error(), "api") {
		t.Fatalf("start during a data-root move = %v; want ErrDataRootMove naming api", err)
	}

	// The move state that cannot be read blocks as well.
	w.dataRootMoving = nil
	w.fail["moves:src"] = errors.New("database is locked")
	if _, err := f.svc.Start(ctx, f.admin, clean.ID); !errors.Is(err, ErrDataRootMove) {
		t.Fatalf("start with the move state unreadable = %v; want ErrDataRootMove", err)
	}
	if codes(f.plan(t, PlanRequest{}).Plan)[FindingDataRootMove] != SeverityBlocking {
		t.Fatal("a plan with the move state unreadable is not blocked")
	}
	delete(w.fail, "moves:src")
	if _, err := f.svc.Start(ctx, f.admin, clean.ID); err != nil {
		t.Fatalf("start after the move ended = %v", err)
	}
}
