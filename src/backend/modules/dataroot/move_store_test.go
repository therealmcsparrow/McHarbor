// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"testing"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

func newMove(env string) Move {
	return Move{EnvironmentID: env, FromRoot: "/srv/old", ToRoot: "/srv/new", GraceHours: 24, RequestedBy: "u1"}
}

func twoItems() []MoveItem {
	return []MoveItem{
		{Kind: "stack", Ref: "s1", Name: "web", OldPath: "/srv/old/web", NewPath: "/srv/new/web", Bytes: 10},
		{Kind: "container", Ref: "c1", Name: "db", OldPath: "/srv/old/db", NewPath: "/srv/new/db", Bytes: 20},
	}
}

func mustCreateMove(t *testing.T, s *MoveStore, m Move, items []MoveItem) (Move, []MoveItem) {
	t.Helper()
	got, gotItems, err := s.CreateMove(context.Background(), m, items)
	if err != nil {
		t.Fatalf("create move: %v", err)
	}
	return got, gotItems
}

func TestMoveMigrationLedgerRunsOnce(t *testing.T) {
	_, database := newTestStore(t)
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name = ?`, "dataroot/174_data_root_moves.sql").Scan(&n); err != nil || n != 1 {
		t.Fatalf("ledger rows for 174 = %d, err %v; want exactly 1", n, err)
	}
}

func TestMoveTablesForeignKeysAreIndexed(t *testing.T) {
	_, database := newTestStore(t)
	for _, table := range []string{"data_root_moves", "data_root_move_items"} {
		fks := columnsOf(t, database, `PRAGMA foreign_key_list(`+table+`)`, 3) // SQL identifier: literal table names above
		if len(fks) == 0 {
			t.Fatalf("%s has no foreign key", table)
		}
		leading := map[string]bool{}
		for _, idx := range columnsOf(t, database, `PRAGMA index_list(`+table+`)`, 1) { // SQL identifier: literal table names above
			for _, col := range columnsOf(t, database, `PRAGMA index_info(`+idx+`)`, 2) { // SQL identifier: index names read from the schema
				leading[col] = true
				break
			}
		}
		for _, col := range fks {
			if !leading[col] {
				t.Errorf("%s.%s is a foreign key with no index leading on it", table, col)
			}
		}
	}
}

func TestCreateMoveStoresMoveAndPendingItems(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	m, items := mustCreateMove(t, s, newMove("env-1"), twoItems())
	if m.ID == "" || m.State != MoveRunning || m.CreatedAt == "" || m.FinishedAt != "" {
		t.Fatalf("move = %+v", m)
	}
	got, err := s.Items(context.Background(), m.ID)
	if err != nil || len(got) != 2 || len(items) != 2 {
		t.Fatalf("items = %+v, %v", got, err)
	}
	for _, it := range got {
		if it.Phase != ItemPending || it.MoveID != m.ID || it.EnvironmentID != "env-1" || it.ID == "" {
			t.Fatalf("item = %+v", it)
		}
	}
	if got[0].Name != "web" || got[1].Name != "db" {
		t.Fatalf("items must keep request order: %+v", got)
	}
}

func TestCreateMoveRefusesASecondOpenMoveOnTheEnvironment(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	mustCreateMove(t, s, newMove("env-1"), twoItems())
	if _, _, err := s.CreateMove(context.Background(), newMove("env-1"), twoItems()); !errors.Is(err, ErrMoveRunning) {
		t.Fatalf("want ErrMoveRunning, got %v", err)
	}
	if _, _, err := s.CreateMove(context.Background(), newMove("env-2"), twoItems()); err != nil {
		t.Fatalf("another environment must not be blocked: %v", err)
	}
}

func TestCreateMoveValidatesInput(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	bad := newMove("env-1")
	bad.GraceHours = MaxGraceHours + 1
	if _, _, err := s.CreateMove(context.Background(), bad, twoItems()); !errors.Is(err, ErrInvalidGrace) {
		t.Fatalf("want ErrInvalidGrace, got %v", err)
	}
	if _, _, err := s.CreateMove(context.Background(), newMove("env-1"), nil); !errors.Is(err, ErrNoMoveItems) {
		t.Fatalf("want ErrNoMoveItems, got %v", err)
	}
}

func TestActiveMoveFollowsTheState(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	ctx := context.Background()
	if _, ok, err := s.ActiveMove(ctx, "env-1"); ok || err != nil {
		t.Fatalf("no move yet, got %v %v", ok, err)
	}
	m, _ := mustCreateMove(t, s, newMove("env-1"), twoItems())
	if got, ok, err := s.ActiveMove(ctx, "env-1"); !ok || err != nil || got.ID != m.ID {
		t.Fatalf("running move must be active, got %+v %v %v", got, ok, err)
	}
	if err := s.SetMoveState(ctx, m.ID, MoveWaiting); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.ActiveMove(ctx, "env-1"); ok || err != nil {
		t.Fatal("a waiting move (only old copies in grace) holds the environment")
	}
	if err := s.SetMoveState(ctx, m.ID, MoveDone); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.ActiveMove(ctx, "env-1"); ok || err != nil {
		t.Fatal("a done move is not active")
	}
	got, err := s.Move(ctx, m.ID)
	if err != nil || got.FinishedAt == "" || got.State != MoveDone {
		t.Fatalf("finished move = %+v, %v", got, err)
	}
	if err := s.SetMoveState(ctx, m.ID, MoveWaiting); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateMove(ctx, newMove("env-1"), twoItems()); err != nil {
		t.Fatalf("a second move while the first only waits: %v", err)
	}
	if err := s.SetMoveState(ctx, m.ID, "bogus"); !errors.Is(err, ErrInvalidMoveState) {
		t.Fatalf("want ErrInvalidMoveState, got %v", err)
	}
	if err := s.SetMoveState(ctx, "missing", MoveDone); !errors.Is(err, ErrMoveNotFound) {
		t.Fatalf("want ErrMoveNotFound, got %v", err)
	}
}

func TestSetItemPhaseIsCompareAndSet(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	ctx := context.Background()
	_, items := mustCreateMove(t, s, newMove("env-1"), twoItems())
	id := items[0].ID
	got, err := s.SetItemPhase(ctx, id, ItemPending, ItemStopping, nil)
	if err != nil || got.Phase != ItemStopping {
		t.Fatalf("pending -> stopping: %+v, %v", got, err)
	}
	if _, err := s.SetItemPhase(ctx, id, ItemPending, ItemCopied, nil); !errors.Is(err, ErrPhaseConflict) {
		t.Fatalf("a stale from-phase must conflict, got %v", err)
	}
	got, err = s.SetItemPhase(ctx, id, ItemStopping, ItemCopied, func(it *MoveItem) {
		it.ManifestSHA256 = "abc"
		it.Bytes = 42
	})
	if err != nil || got.ManifestSHA256 != "abc" || got.Bytes != 42 || got.Phase != ItemCopied {
		t.Fatalf("mutation lost: %+v, %v", got, err)
	}
	if _, err := s.SetItemPhase(ctx, id, ItemCopied, "bogus", nil); !errors.Is(err, ErrInvalidPhase) {
		t.Fatalf("want ErrInvalidPhase, got %v", err)
	}
	if _, err := s.SetItemPhase(ctx, "missing", ItemCopied, ItemVerified, nil); !errors.Is(err, ErrMoveItemNotFound) {
		t.Fatalf("want ErrMoveItemNotFound, got %v", err)
	}
	if _, err := s.SetItemPhase(ctx, id, ItemCopied, ItemVerified, func(it *MoveItem) { it.ID, it.MoveID, it.Phase = "x", "y", ItemDone }); err != nil {
		t.Fatal(err)
	}
	again, err := s.Item(ctx, id)
	if err != nil || again.ID != id || again.MoveID != items[0].MoveID || again.Phase != ItemVerified {
		t.Fatalf("identity and phase must not be mutable through the callback: %+v, %v", again, err)
	}
}

func TestOpenItemsAndDueDeletes(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	ctx := context.Background()
	_, items := mustCreateMove(t, s, newMove("env-1"), twoItems())
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute).Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339)
	walk := []string{ItemPending, ItemStopping, ItemCopied, ItemVerified, ItemSwitching, ItemSwitched, ItemHealthy, ItemGrace}
	for i, it := range items {
		due := past
		if i == 1 {
			due = future
		}
		for j := 1; j < len(walk); j++ {
			var mut func(*MoveItem)
			if walk[j] == ItemGrace {
				mut = func(m *MoveItem) { m.DeleteAfter = due }
			}
			if _, err := s.SetItemPhase(ctx, it.ID, walk[j-1], walk[j], mut); err != nil {
				t.Fatal(err)
			}
		}
	}
	open, err := s.OpenItems(ctx)
	if err != nil || len(open) != 2 {
		t.Fatalf("open = %+v, %v", open, err)
	}
	due, err := s.DueDeletes(ctx, now)
	if err != nil || len(due) != 1 || due[0].ID != items[0].ID {
		t.Fatalf("due = %+v, %v", due, err)
	}
	if _, err := s.SetItemPhase(ctx, items[0].ID, ItemGrace, ItemKept, nil); err != nil {
		t.Fatal(err)
	}
	if due, err := s.DueDeletes(ctx, now); err != nil || len(due) != 0 {
		t.Fatalf("a kept copy is never due: %+v", due)
	}
	open, err = s.OpenItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].ID != items[1].ID {
		t.Fatalf("kept is terminal for recovery: %+v", open)
	}
}

func TestListMovesPaginatesNewestFirst(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	ctx := context.Background()
	var ids []string
	for range 3 {
		m, _ := mustCreateMove(t, s, newMove("env-1"), twoItems())
		if err := s.SetMoveState(ctx, m.ID, MoveDone); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	mustCreateMove(t, s, newMove("env-2"), twoItems())
	page, total, err := s.ListMoves(ctx, "env-1", 1, 2)
	if err != nil || total != 3 || len(page) != 2 || page[0].ID != ids[2] || page[1].ID != ids[1] {
		t.Fatalf("page 1 = %+v total %d, %v", page, total, err)
	}
	page, _, err = s.ListMoves(ctx, "env-1", 2, 2)
	if err != nil || len(page) != 1 || page[0].ID != ids[0] {
		t.Fatalf("page 2 = %+v, %v", page, err)
	}
}

func TestDeletingTheEnvironmentCascadesMoves(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	ctx := context.Background()
	m, items := mustCreateMove(t, s, newMove("env-1"), twoItems())
	if _, err := database.Exec(`DELETE FROM environments WHERE id = ?`, "env-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Move(ctx, m.ID); !errors.Is(err, ErrMoveNotFound) {
		t.Fatalf("move must cascade, got %v", err)
	}
	if _, err := s.Item(ctx, items[0].ID); !errors.Is(err, ErrMoveItemNotFound) {
		t.Fatalf("items must cascade, got %v", err)
	}
}
