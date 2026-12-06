// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"testing"
	"time"
)

func waitPhase(t *testing.T, ef *engineFixture, m Move, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ef.items(t, m)["a"].Phase == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("item never reached %s: %s", want, ef.items(t, m)["a"].Phase)
}

func TestRecoveryJobDrivesOnlyTheEnvironmentsThisNodeHolds(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.svc.Reconcile(context.Background())
	ef.svc.engine.wg.Wait()
	if got := ef.items(t, m)["a"].Phase; got != ItemPending {
		t.Fatalf("a node without the agent drove the move: %s", got)
	}
	ef.svc.holds = func(string) bool { return true }
	ef.svc.Reconcile(context.Background())
	waitPhase(t, ef, m, ItemGrace)
}

func TestTheLocalEnvironmentIsDrivenByTheLeaderOnly(t *testing.T) {
	ef := newEngineFixture(t)
	if _, err := ef.svc.db.Exec(`UPDATE environments SET connection_type = 'socket' WHERE id = ?`, envAgent); err != nil {
		t.Fatal(err)
	}
	ef.svc.holds = func(string) bool { return true }
	ef.svc.leads = func(context.Context) bool { return false }
	if ef.svc.drives(context.Background(), envAgent) {
		t.Fatal("a follower drives the local environment")
	}
	ef.svc.leads = func(context.Context) bool { return true }
	if !ef.svc.drives(context.Background(), envAgent) {
		t.Fatal("the leader does not drive the local environment")
	}
	if ef.svc.drives(context.Background(), envTCP) {
		t.Fatal("a tcp environment is driven")
	}
}

func TestRecoveryJobSkipsDemoMode(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.demo = true
	ef.svc.holds = func(string) bool { return true }
	ef.svc.Reconcile(context.Background())
	ef.svc.engine.wg.Wait()
	if got := ef.items(t, m)["a"].Phase; got != ItemPending {
		t.Fatalf("demo mode drove a move: %s", got)
	}
	job := newRecoveryJob(ef.svc)
	if err := job.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := job.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := ef.items(t, m)["a"].Phase; got != ItemPending {
		t.Fatalf("the job ran in demo mode: %s", got)
	}
}

func TestRecoveryJobStartsAndStops(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, _ := ef.start(t, 0, Actor{UserID: userMover}, "a")
	ef.svc.holds = func(string) bool { return true }
	job := newRecoveryJob(ef.svc)
	job.every = 10 * time.Millisecond
	if err := job.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, ef, m, ItemDone)
	if err := job.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}
