// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"testing"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
)

// TestBuildLogCursorKeepsBuildsFinishedInTheSameSecond: a run stopped by the budget after the first
// of two builds finishing in the same second reads the second one next time.
func TestBuildLogCursorKeepsBuildsFinishedInTheSameSecond(t *testing.T) {
	_, database := newTestService(t)
	if _, err := database.Exec(`INSERT INTO build_definitions (id, name, repo_url, repository, created_at, updated_at) VALUES ('d1', 'web', 'https://example.test/r.git', 'web', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"b1", "b2"} {
		if _, err := database.Exec(`INSERT INTO build_runs (id, definition_id, environment_id, status, log, finished_at, created_at, updated_at)
			VALUES (?, 'd1', 'e1', 'succeeded', 'log', '2026-12-19T10:00:00Z', 'x', 'x')`, id); err != nil {
			t.Fatal(err)
		}
	}
	src := buildLogLeakSource{db: database}
	cursors := map[string]string{}
	var seen []string
	stopAfterOne := true
	scope := leakscanc.Scope{
		Cursor:    func(_ context.Context, k string) string { return cursors[k] },
		SetCursor: func(_ context.Context, k, v string) error { cursors[k] = v; return nil },
	}
	emit := func(c leakscanc.Chunk) error {
		if stopAfterOne && len(seen) == 1 {
			return leakscanc.ErrBudget
		}
		seen = append(seen, c.ResourceID)
		return nil
	}
	if err := src.Scan(context.Background(), scope, emit); !errors.Is(err, leakscanc.ErrBudget) {
		t.Fatalf("first run = %v, want the budget stop", err)
	}
	stopAfterOne = false
	if err := src.Scan(context.Background(), scope, emit); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] == seen[1] {
		t.Fatalf("builds read = %v, want both, once each", seen)
	}
}
