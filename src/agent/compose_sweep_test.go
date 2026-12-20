// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweepComposeRunsRemovesOnlyStaleRunFolders(t *testing.T) {
	data := t.TempDir()
	parent := filepath.Join(data, "compose-runs")
	now := time.Now()
	mk := func(name string, age time.Duration) string {
		p := filepath.Join(parent, name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		when := now.Add(-age)
		if err := os.Chtimes(p, when, when); err != nil {
			t.Fatal(err)
		}
		return p
	}
	stale := mk("run-old", composeRunStaleAfter+time.Minute)
	fresh := mk("run-live", time.Minute)
	other := mk("keep-me", 24*time.Hour)

	if got := sweepComposeRuns(data, now, slog.Default()); got != 1 {
		t.Fatalf("removed %d, want 1", got)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the stale snapshot is still there: %v", err)
	}
	for _, p := range []string{fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", p, err)
		}
	}
}
