// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"database/sql"
	"log/slog"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

func TestMergeEnvironmentsRunsTheMergedHookOnlyAfterACommit(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "merge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing db: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range []string{"src", "tgt"} {
		mustExec(t, database, `INSERT INTO environments (id, name) VALUES (?, ?)`, id, id)
	}
	bus := hooks.NewBus()
	svc := NewService(database, docker.NewClientPool(database, nil, slog.Default()), nil, nil, WithBus(bus))

	var calls [][2]string
	if _, err := hooks.Subscribe(bus, envc.MergedEvent, func(_ context.Context, m envc.Merged) {
		calls = append(calls, [2]string{m.SourceID, m.TargetID})
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.MergeEnvironments(context.Background(), "src", "tgt", true); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if _, err := svc.MergeEnvironments(context.Background(), "src", "tgt", false); err != nil {
		t.Fatalf("merge: %v", err)
	}
	// Close drains the queue, so every published event has been delivered after it.
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0] != [2]string{"src", "tgt"} {
		t.Fatalf("hook calls = %v, want one call (src, tgt)", calls)
	}
}

func TestDeleteRunsTheDeletedHookOnlyWhenARowWasRemoved(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "delete.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing db: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	mustExec(t, database, `INSERT INTO environments (id, name) VALUES ('gone', 'gone')`)
	bus := hooks.NewBus()
	svc := NewService(database, docker.NewClientPool(database, nil, slog.Default()), nil, nil, WithBus(bus))

	var calls []string
	if _, err := hooks.Subscribe(bus, envc.DeletedEvent, func(_ context.Context, d envc.Deleted) {
		calls = append(calls, d.ID)
	}); err != nil {
		t.Fatal(err)
	}

	if err := svc.Delete(context.Background(), "missing"); err == nil {
		t.Fatal("deleting an unknown environment did not fail")
	}
	if err := svc.Delete(context.Background(), "gone"); err != nil {
		t.Fatal(err)
	}
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0] != "gone" {
		t.Fatalf("hook calls = %v, want one call for gone", calls)
	}
}
