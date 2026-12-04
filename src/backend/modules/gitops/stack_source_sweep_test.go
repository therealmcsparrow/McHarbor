// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "testing"

// TestSweepOrphanedStackSourcesKeepsLiveLinks: a link whose stack was deleted is removed, the
// link of a stack that still exists is kept, and a second sweep finds nothing.
func TestSweepOrphanedStackSourcesKeepsLiveLinks(t *testing.T) {
	database := newTestDB(t)
	mustExec(t, database, `INSERT INTO stacks (id, name, project_path) VALUES ('live', 'web', '/data/stacks/web')`)
	mustExec(t, database, `INSERT INTO gitops_stack_sources (id, stack_id, repo_id) VALUES ('s1', 'live', 'r'), ('s2', 'gone', 'r')`)
	svc := NewService(database, nil)

	swept, err := svc.SweepOrphanedStackSources(t.Context())
	if err != nil || swept != 1 {
		t.Fatalf("sweep = %d, %v; want 1 orphan removed", swept, err)
	}
	var left []string
	rows, err := database.QueryContext(t.Context(), `SELECT stack_id FROM gitops_stack_sources ORDER BY stack_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Log(err)
		}
	}()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		left = append(left, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != "live" {
		t.Fatalf("links left %v, want only the live stack's", left)
	}
	if again, err := svc.SweepOrphanedStackSources(t.Context()); err != nil || again != 0 {
		t.Fatalf("second sweep = %d, %v; want nothing", again, err)
	}
}
