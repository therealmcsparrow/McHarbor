// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// approvalGroup is an unbalanced two-host group that requires approval, with a mover that counts calls.
func approvalGroup(t *testing.T, mode string) (*Service, BalanceGroup, *atomic.Int32) {
	t.Helper()
	svc, db := balanceTestService(t)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 20000, true)
	seedBalanceVM(t, db, "vm2", "env1", StateRunning, 20000, true)
	moved := &atomic.Int32{}
	svc.moveGuest = func(context.Context, string, MigrateRequest) (MigrationStatus, error) {
		moved.Add(1)
		return MigrationStatus{State: MigrationCompleted}, nil
	}
	req := true
	g, err := svc.SaveBalanceGroup(context.Background(), "", "u1", BalanceGroupInput{
		Name: "rack", EnvironmentIDs: []string{"env1", "env2"}, Mode: mode, RequireApproval: &req,
		WindowCron: strPtr("*/30 * * * *"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !g.RequireApproval {
		t.Fatal("the setting did not round-trip")
	}
	return svc, g, moved
}

func waitMoved(t *testing.T, moved *atomic.Int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for moved.Load() < want && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := moved.Load(); got != want {
		t.Fatalf("moves run = %d, want %d", got, want)
	}
}

func TestApplyOnAGroupThatRequiresApprovalOnlyQueuesAProposal(t *testing.T) {
	svc, g, moved := approvalGroup(t, balModeApproval)
	ctx := context.Background()
	result, err := svc.ApplyBalance(ctx, g, "u1", nil, true)
	if err != nil || result.ProposalID == "" || len(result.Accepted) == 0 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	time.Sleep(100 * time.Millisecond)
	if moved.Load() != 0 {
		t.Fatal("a move ran before anyone approved it")
	}
	items, err := svc.pendingApprovals(ctx)
	if err != nil || len(items) != 1 || items[0].Key != result.ProposalID || items[0].RequesterID != "u1" || items[0].Title != "rack" {
		t.Fatalf("pending = %+v, %v", items, err)
	}
	if _, err := svc.ApplyBalance(ctx, g, "u1", nil, true); !errors.Is(err, ErrBalanceBusy) {
		t.Fatalf("a second apply while one waits = %v, want ErrBalanceBusy", err)
	}
}

func TestApprovedProposalRunsItsMovesOnceAndDeniedRunsNone(t *testing.T) {
	svc, g, moved := approvalGroup(t, balModeApproval)
	ctx := context.Background()
	result, err := svc.ApplyBalance(ctx, g, "u1", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	status, err := svc.DecideProposal(ctx, result.ProposalID, balPropApproved)
	if err != nil || status != balPropApproved {
		t.Fatalf("approve = %q, %v", status, err)
	}
	waitMoved(t, moved, int32(len(result.Accepted)))
	if status, err := svc.DecideProposal(ctx, result.ProposalID, balPropApproved); err != nil || status != balPropApproved {
		t.Fatalf("a retried verdict must be accepted and leave the proposal approved: %q, %v", status, err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := moved.Load(); got != int32(len(result.Accepted)) {
		t.Fatalf("a retried approval ran moves again: %d", got)
	}
	if items, _ := svc.pendingApprovals(ctx); len(items) != 0 {
		t.Fatalf("a settled proposal is still listed: %+v", items)
	}
}

func TestDeniedProposalRunsNothingAndFreesTheGroup(t *testing.T) {
	svc, g, moved := approvalGroup(t, balModeApproval)
	ctx := context.Background()
	result, err := svc.ApplyBalance(ctx, g, "u1", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := svc.DecideProposal(ctx, result.ProposalID, balPropDenied); err != nil || status != balPropDenied {
		t.Fatalf("deny = %q, %v", status, err)
	}
	time.Sleep(100 * time.Millisecond)
	if moved.Load() != 0 {
		t.Fatal("a denied proposal ran a move")
	}
	if again, err := svc.ApplyBalance(ctx, g, "u1", nil, true); err != nil || again.ProposalID == "" {
		t.Fatalf("a denied proposal must not block the next one: %+v, %v", again, err)
	}
}

func TestUnknownProposalAndVerdictAreRefused(t *testing.T) {
	svc, g, _ := approvalGroup(t, balModeApproval)
	ctx := context.Background()
	if _, err := svc.DecideProposal(ctx, "nope", balPropApproved); !errors.Is(err, ErrProposalUnknown) {
		t.Fatalf("unknown key = %v", err)
	}
	result, err := svc.ApplyBalance(ctx, g, "u1", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DecideProposal(ctx, result.ProposalID, "maybe"); !errors.Is(err, ErrBalanceInvalid) {
		t.Fatalf("unknown verdict = %v", err)
	}
}

func TestAutomaticRunQueuesOneProposalInsteadOfMoving(t *testing.T) {
	svc, g, moved := approvalGroup(t, balModeAutomatic)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := svc.RunAutomatic(ctx, g); err != nil {
			t.Fatal(err)
		}
	}
	if moved.Load() != 0 {
		t.Fatal("an automatic run moved a guest without approval")
	}
	items, err := svc.pendingApprovals(ctx)
	if err != nil || len(items) != 1 || items[0].RequesterID != "" {
		t.Fatalf("two runs must queue one proposal with no human requester: %+v, %v", items, err)
	}
}

func TestGroupWithoutTheSettingStillAppliesImmediately(t *testing.T) {
	svc, db := balanceTestService(t)
	seedBalanceVM(t, db, "vm1", "env1", StateRunning, 20000, true)
	seedBalanceVM(t, db, "vm2", "env1", StateRunning, 20000, true)
	var moved atomic.Int32
	svc.moveGuest = func(context.Context, string, MigrateRequest) (MigrationStatus, error) {
		moved.Add(1)
		return MigrationStatus{State: MigrationCompleted}, nil
	}
	g, err := svc.SaveBalanceGroup(context.Background(), "", "u1", BalanceGroupInput{
		Name: "g", EnvironmentIDs: []string{"env1", "env2"}, Mode: balModeApproval,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.ApplyBalance(context.Background(), g, "u1", nil, true)
	if err != nil || result.ProposalID != "" {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	waitMoved(t, &moved, int32(len(result.Accepted)))
}
