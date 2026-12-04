// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// syncBuffer lets the sweeper goroutine write its log line while the test polls it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// StartTempSweeper(ctx, db, dataDir, logger) replaces SweepLocalBackupOrphans: it sweeps once at start
// (first tick immediately), then hourly until ctx ends, and logs "backup temp sweep".
func TestStartTempSweeperSweepsAtStartAndLogs(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "sweep.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Log(err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	data := t.TempDir()
	spool := filepath.Join(t.TempDir(), "spool")
	t.Setenv("MCHARBOR_BACKUP_TEMP_DIR", spool)
	dir := LocalBackupDir(data)
	staleRun := filepath.Join(spool, "mcharbor-run-stale")
	freshRun := filepath.Join(spool, "mcharbor-run-fresh")
	foreign := filepath.Join(spool, "their-data")
	for _, d := range []string{staleRun, freshRun, foreign, dir} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	stalePartial := filepath.Join(dir, ".mcharbor-agent-backup-123.tar")
	freshPartial := filepath.Join(dir, ".mcharbor-backup-456.tar")
	for _, p := range []string{stalePartial, freshPartial} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-90 * time.Minute)
	for _, p := range []string{staleRun, stalePartial, foreign} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	logs := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	StartTempSweeper(ctx, database, data, slog.New(slog.NewTextHandler(logs, nil)))

	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(logs.String(), "backup temp sweep") {
		if time.Now().After(deadline) {
			t.Fatalf("no first sweep at start; log: %q", logs.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	line := logs.String()
	for _, want := range []string{"removed=2", "bytes=1", "kept_owned=0", "older_than_2h=0"} {
		if !strings.Contains(line, want) {
			t.Errorf("sweep log line lacks %s: %q", want, line)
		}
	}
	for _, p := range []string{staleRun, stalePartial} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("stale %s should be removed by the first sweep", p)
		}
	}
	for _, p := range []string{freshRun, freshPartial, foreign} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must stay: %v", p, err)
		}
	}
	cancel()
}

// TestTempSweepLoopSweepsAtStartThenOnEveryTick proves the ticker re-arms: one sweep at once, more on the interval,
// and none after ctx ends.
func TestTempSweepLoopSweepsAtStartThenOnEveryTick(t *testing.T) {
	var n atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	startTempSweepLoop(ctx, 5*time.Millisecond, func() { n.Add(1) })
	deadline := time.Now().Add(10 * time.Second)
	for n.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("only %d sweeps ran; the ticker never re-fired", n.Load())
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	time.Sleep(50 * time.Millisecond)
	settled := n.Load()
	time.Sleep(50 * time.Millisecond)
	if n.Load() != settled {
		t.Fatal("the sweep kept running after ctx ended")
	}
}
