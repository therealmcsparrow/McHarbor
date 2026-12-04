// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func TestBalanceHistoryReportTypeIsPrefixedWithThePluginAndDeclared(t *testing.T) {
	var found bool
	for _, decl := range kvmReportSpec().Types {
		if decl.Key == reportVMBalanceHistory {
			found = true
			if decl.LabelKey != "vm:reports.balanceHistory.label" || !decl.EnvironmentScoped {
				t.Fatalf("decl = %+v", decl)
			}
		}
	}
	if !found || reportVMBalanceHistory[:4] != "kvm-" {
		t.Fatal("the balancing history type must be declared under the plugin's own prefix")
	}
}

func TestAssessBalanceHistoryReadsScoresAndOutcomesPerGroup(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	moves := []BalanceMove{
		{GroupID: "g1", Trigger: "manual", Status: balMoveCompleted, ScoreBefore: 30, ScoreAfter: 20, CreatedAt: at},
		{GroupID: "g1", Trigger: "approved", Status: balMoveCompleted, ScoreBefore: 20, ScoreAfter: 12, CreatedAt: at.Add(8 * 24 * time.Hour)},
		{GroupID: "g1", Trigger: "approved", Status: balMoveFailed, Error: "no bridge", ScoreBefore: 12, ScoreAfter: 5, CreatedAt: at.Add(8*24*time.Hour + time.Hour)},
		{GroupID: "g2", Trigger: "automatic", Status: balMoveRunning, ScoreBefore: 9, ScoreAfter: 4, CreatedAt: at},
	}
	h := assessBalanceHistory(moves, map[string]string{"g1": "rack", "g2": "lab"})
	if h.completed != 2 || h.failed != 1 || len(h.groups) != 2 || len(h.failures) != 1 {
		t.Fatalf("history = %+v", h)
	}
	g := h.groups[0]
	if g.name != "rack" || g.before != 30 || !g.hasAfter || g.after != 12 || g.failed != 1 {
		t.Fatalf("a group starts from its first move's score and ends at its last completed move's: %+v", g)
	}
	if lab := h.groups[1]; lab.hasAfter || lab.completed != 0 {
		t.Fatalf("a group with only a running move has no after score: %+v", lab)
	}
	if h.byTrigger["approved"] != 2 || len(h.byWeek) != 2 {
		t.Fatalf("triggers = %v, weeks = %v", h.byTrigger, h.byWeek)
	}
}

func TestBalanceHistoryReportBuildsFromRecordedMoves(t *testing.T) {
	svc, _ := balanceTestService(t)
	ctx := context.Background()
	if _, err := svc.recordBalanceMove(ctx, BalanceMove{
		GroupID: "g1", VMID: "vm1", VMName: "guest-vm1", From: "env1", To: "env2", Trigger: balTriggerManual,
		Status: balMoveCompleted, ScoreBefore: 25, ScoreAfter: 10,
	}, "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.recordBalanceMove(ctx, BalanceMove{
		GroupID: "g1", VMID: "vm2", VMName: "guest-vm2", From: "env3", To: "env4", Trigger: balTriggerManual, Status: balMoveFailed,
	}, "u1"); err != nil {
		t.Fatal(err)
	}
	r := &reportProvider{plugin: &KVMPlugin{svc: svc, logger: svc.logger}}
	req := plugin.ReportRequest{TypeKey: reportVMBalanceHistory, EnvironmentID: "env1", PeriodStart: time.Now().Add(-time.Hour), PeriodEnd: time.Now().Add(time.Hour)}
	res, err := r.buildBalanceHistory(ctx, req, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var moves string
	for _, b := range res.Sections[0].Blocks {
		for _, k := range b.KPIs {
			if k.Label == "Moves" {
				moves = k.Value
			}
		}
	}
	if moves != "1" {
		t.Fatalf("a report narrowed to env1 must count only the move that touches it, got %q", moves)
	}
}
