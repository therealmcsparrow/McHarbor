// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
)

// countingLeader records each leadership question by role; the plan scheduler asks
// "container-backup-scheduler" on its first tick, which is how a test sees it started.
type countingLeader struct {
	mu    sync.Mutex
	asked map[string]int
}

func (c *countingLeader) LeaderOf(_ context.Context, name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked[name]++
	return false
}

func (c *countingLeader) NodeID() string { return "node-a" }

func (c *countingLeader) count(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.asked[name]
}

func startBackgroundJob(t *testing.T) *countingLeader {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "job.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := &Service{db: database, logger: logger}
	leader := &countingLeader{asked: map[string]int{}}
	job := BackgroundJob(svc, database, t.TempDir(), leader, "node-a", logger)
	if err := job.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := job.Stop(context.Background()); err != nil {
			t.Errorf("stopping the job: %v", err)
		}
	})
	return leader
}

// waitForScheduler reports whether the plan scheduler asked for leadership within wait.
func waitForScheduler(leader *countingLeader, wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if leader.count("container-backup-scheduler") > 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// TestBackgroundJobSkipsTheSchedulerInDemoMode: a demo instance runs on simulated
// environments, so it must never launch planned backups, while a normal boot does.
func TestBackgroundJobSkipsTheSchedulerInDemoMode(t *testing.T) {
	if !waitForScheduler(startBackgroundJob(t), 2*time.Second) {
		t.Fatal("outside demo mode the plan scheduler must start; the test cannot see it otherwise")
	}

	dir := t.TempDir()
	m, err := coredemo.NewMarker("u")
	if err != nil {
		t.Fatal(err)
	}
	if err := coredemo.WriteMarker(dir, m); err != nil {
		t.Fatal(err)
	}
	if _, err := coredemo.Load(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := coredemo.Load(t.TempDir()); err != nil {
			t.Errorf("leaving demo mode: %v", err)
		}
	})
	if waitForScheduler(startBackgroundJob(t), 300*time.Millisecond) {
		t.Fatal("demo mode started the backup plan scheduler")
	}
}
