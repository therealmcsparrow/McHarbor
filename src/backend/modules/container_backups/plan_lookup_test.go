// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"testing"
)

// TestPlanLookupAnswersPresentAndAbsent is G6's input: a container with a plan on its own
// environment answers that plan (an enabled one before a paused one), and a container with
// none, or with a plan only on another environment, answers "no plan" without an error.
func TestPlanLookupAnswersPresentAndAbsent(t *testing.T) {
	_, database := newStageService(t)
	const now = "2026-12-05T00:00:00Z"
	plan := `INSERT INTO container_backup_plans (id, name, environment_id, container_id, container_name, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	for _, row := range [][]any{
		{"p-paused", "web paused", "env1", "cid-web", "web", 0, now, now},
		{"p-web", "web", "env1", "cid-web", "web", 1, now, now},
		{"p-elsewhere", "db", "env2", "cid-db", "db", 1, now, now},
	} {
		if _, err := database.Exec(plan, row...); err != nil {
			t.Fatalf("seeding plan: %v", err)
		}
	}

	lookup := NewPlanLookup(database)
	ctx := context.Background()

	id, ok, err := lookup.PlanFor(ctx, "env1", "cid-web")
	if err != nil || !ok || id != "p-web" {
		t.Fatalf("PlanFor(env1, cid-web) = %q, %v, %v; want p-web, true, nil", id, ok, err)
	}
	for _, tc := range []struct{ env, cid string }{{"env1", "cid-none"}, {"env1", "cid-db"}, {"env2", "cid-web"}} {
		id, ok, err := lookup.PlanFor(ctx, tc.env, tc.cid)
		if err != nil || ok || id != "" {
			t.Fatalf("PlanFor(%s, %s) = %q, %v, %v; want no plan", tc.env, tc.cid, id, ok, err)
		}
	}
	if _, ok, err := lookup.PlanFor(ctx, "env1", ""); err != nil || ok {
		t.Fatalf("an empty container id must answer no plan, got %v, %v", ok, err)
	}
}
