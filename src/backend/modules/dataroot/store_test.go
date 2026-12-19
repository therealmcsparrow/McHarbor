// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

func newTestStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "dataroot.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range []string{"env-1", "env-2"} {
		if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES (?, ?)`, id, id); err != nil {
			t.Fatalf("seed environment: %v", err)
		}
	}
	return NewStore(database), database
}

func TestModuleLedgerRunsSchemaOnce(t *testing.T) {
	_, database := newTestStore(t)
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name = ?`, "dataroot/172_data_roots.sql").Scan(&n); err != nil || n != 1 {
		t.Fatalf("ledger rows for 172 = %d, err %v; want exactly 1", n, err)
	}
	for _, table := range []string{"environment_data_roots", "data_root_allocations"} {
		if err := database.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil { // SQL identifier: literal table names above
			t.Fatalf("%s missing: %v", table, err)
		}
	}
}

func TestEveryForeignKeyOfTheModuleIsIndexed(t *testing.T) {
	_, database := newTestStore(t)
	for _, table := range []string{"environment_data_roots", "data_root_allocations"} {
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

func columnsOf(t *testing.T, database *sql.DB, query string, col int) []string {
	t.Helper()
	rows, err := database.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // test teardown
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		if s, ok := vals[col].(string); ok {
			out = append(out, s)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGetOfAnEnvironmentWithoutARowIsNotFound(t *testing.T) {
	s, _ := newTestStore(t)
	if _, err := s.Get(context.Background(), "env-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestPutStoresRootAndKeepsSuggestion(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	if err := s.SetSuggestion(ctx, "env-1", "/mnt/user/appdata", "unraid"); err != nil {
		t.Fatal(err)
	}
	row, err := s.Put(ctx, "env-1", "/srv/data", 48)
	if err != nil {
		t.Fatal(err)
	}
	if row.DataRoot != "/srv/data" || row.GraceHours != 48 || row.SuggestedRoot != "/mnt/user/appdata" || row.SuggestedPlatform != "unraid" {
		t.Fatalf("unexpected row %+v", row)
	}
	row, err = s.Put(ctx, "env-1", "", 24)
	if err != nil || row.DataRoot != "" || row.SuggestedRoot != "/mnt/user/appdata" {
		t.Fatalf("clearing must keep the suggestion, got %+v %v", row, err)
	}
	if got := mustGet(t, s, "env-1"); got.ID != row.ID {
		t.Fatal("Put must update the one row of the environment, not add another")
	}
}

func TestPutRefusesGraceOutsideTheRange(t *testing.T) {
	s, _ := newTestStore(t)
	for _, g := range []int{-1, 721} {
		if _, err := s.Put(context.Background(), "env-1", "/srv/data", g); !errors.Is(err, ErrInvalidGrace) {
			t.Fatalf("grace %d: want ErrInvalidGrace, got %v", g, err)
		}
	}
	if _, err := s.Put(context.Background(), "env-1", "/srv/data", 0); err != nil {
		t.Fatalf("grace 0 is valid: %v", err)
	}
	if _, err := s.Put(context.Background(), "env-1", "/srv/data", 720); err != nil {
		t.Fatalf("grace 720 is valid: %v", err)
	}
}

func TestSetAppliedRecordsConfirmationAndError(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	if _, err := s.Put(ctx, "env-1", "/srv/data", 24); err != nil {
		t.Fatal(err)
	}
	if err := s.SetApplied(ctx, "env-1", "/srv/data", ""); err != nil {
		t.Fatal(err)
	}
	row := mustGet(t, s, "env-1")
	if row.AppliedRoot != "/srv/data" || row.AppliedAt == "" || row.LastErrorCode != "" {
		t.Fatalf("applied not recorded: %+v", row)
	}
	if err := s.SetApplied(ctx, "env-1", "", "unsupported"); err != nil {
		t.Fatal(err)
	}
	row = mustGet(t, s, "env-1")
	if row.LastErrorCode != "unsupported" || row.AppliedRoot != "" {
		t.Fatalf("error not recorded: %+v", row)
	}
}

func TestListWithRootSkipsUnsetRows(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	mustPut(t, s, "env-1", "/srv/data", 24)
	if err := s.SetSuggestion(ctx, "env-2", "/volume1/docker", "synology"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListWithRoot(ctx)
	if err != nil || len(rows) != 1 || rows[0].EnvironmentID != "env-1" {
		t.Fatalf("got %+v %v", rows, err)
	}
}

func TestDeletingTheEnvironmentCascades(t *testing.T) {
	s, database := newTestStore(t)
	ctx := context.Background()
	mustPut(t, s, "env-1", "/srv/data", 24)
	if _, _, err := s.Claim(ctx, "env-1", Allocation{Name: "web", Kind: "stack", Ref: "s1", Path: "/srv/data/web"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`DELETE FROM environments WHERE id = ?`, "env-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "env-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("row must cascade, got %v", err)
	}
	if got, err := s.Allocations(ctx, "env-1"); err != nil || len(got) != 0 {
		t.Fatalf("allocations must cascade, got %+v", got)
	}
}

func TestClaimRefusesALiveOwnerAndNamesIt(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	a := Allocation{Name: "web", Kind: "stack", Ref: "s1", Path: "/srv/data/web"}
	if _, reused, err := s.Claim(ctx, "env-1", a); err != nil || reused {
		t.Fatalf("first claim: reused=%v err=%v", reused, err)
	}
	_, _, err := s.Claim(ctx, "env-1", Allocation{Name: "web", Kind: "container", Ref: "c9", Path: "/srv/data/web"})
	var taken *NameTakenError
	if !errors.As(err, &taken) || taken.Owner.Ref != "s1" || taken.Owner.Kind != "stack" {
		t.Fatalf("want NameTakenError naming s1, got %v", err)
	}
	if !errors.Is(err, ErrNameTaken) {
		t.Fatal("NameTakenError must match ErrNameTaken")
	}
	if _, _, err := s.Claim(ctx, "env-2", a); err != nil {
		t.Fatalf("the same name on another environment is free: %v", err)
	}
}

func TestClaimReusesAReleasedAllocationOfTheSameKind(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	a := Allocation{Name: "web", Kind: "stack", Ref: "s1", Path: "/srv/data/web"}
	if _, _, err := s.Claim(ctx, "env-1", a); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Release(ctx, "env-1", "web"); err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	a.Ref = "s2"
	got, reused, err := s.Claim(ctx, "env-1", a)
	if err != nil || !reused || got.Ref != "s2" || got.ReleasedAt != "" {
		t.Fatalf("reuse: %+v reused=%v err=%v", got, reused, err)
	}
	if ok, err := s.Release(ctx, "env-1", "web"); err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	if _, _, err := s.Claim(ctx, "env-1", Allocation{Name: "web", Kind: "container", Ref: "c1", Path: "/srv/data/web"}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("a released folder of another kind holds that kind's data and must stay refused, got %v", err)
	}
}

func TestConcurrentClaimsLeaveOneOwner(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	errs := make(chan error, 8)
	for i := range 8 {
		go func() {
			_, _, err := s.Claim(ctx, "env-1", Allocation{Name: "web", Kind: "stack", Ref: string(rune('a' + i)), Path: "/srv/data/web"})
			errs <- err
		}()
	}
	won := 0
	for range 8 {
		if err := <-errs; err == nil {
			won++
		} else if !errors.Is(err, ErrNameTaken) {
			t.Fatalf("unexpected error %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("exactly one claim may win, got %d", won)
	}
}

// beforeExecConnector runs hook before every Exec on the connections it hands out, so a test can
// commit a rival write on another connection after a transaction read but before it writes.
type beforeExecConnector struct {
	driver.Connector
	hook func(query string)
}

func (c beforeExecConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return beforeExecConn{Conn: conn, hook: c.hook}, nil
}

type beforeExecConn struct {
	driver.Conn
	hook func(query string)
}

func (c beforeExecConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
}

func (c beforeExecConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

func (c beforeExecConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.hook(query)
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
}

// TestClaimRetriesAStaleSnapshot makes SQLITE_BUSY_SNAPSHOT certain: the claim's transaction has
// read (no owner) when a rival commits the same name on another connection, so its INSERT fails as
// busy and busy_timeout cannot help. Only the retry lets the claim re-read and refuse with
// ErrNameTaken instead of surfacing the raw busy error.
func TestClaimRetriesAStaleSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dataroot.db")
	rival, err := coredb.OpenSQLite(path)
	if err != nil {
		t.Fatalf("open rival: %v", err)
	}
	t.Cleanup(func() { _ = rival.Close() }) //nolint:errcheck // test teardown
	if err := coredb.Migrate(rival, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := rival.Exec(`INSERT INTO environments (id, name) VALUES ('env-1', 'env-1')`); err != nil {
		t.Fatalf("seed environment: %v", err)
	}

	ctx := context.Background()
	rivalStore := NewStore(rival)
	fired := 0
	hook := func(query string) {
		if fired > 0 || !strings.Contains(query, "INSERT INTO data_root_allocations") {
			return
		}
		fired++
		if _, _, err := rivalStore.Claim(ctx, "env-1", Allocation{Name: "web", Kind: "stack", Ref: "rival", Path: "/srv/data/web"}); err != nil {
			t.Errorf("rival claim: %v", err)
		}
	}
	claimant, err := coredb.OpenContext(ctx, coredb.Config{Driver: coredb.DriverSQLite, Path: path,
		Wrap: func(c driver.Connector, _ coredb.Driver) driver.Connector {
			return beforeExecConnector{Connector: c, hook: hook}
		}})
	if err != nil {
		t.Fatalf("open claimant: %v", err)
	}
	t.Cleanup(func() { _ = claimant.Close() }) //nolint:errcheck // test teardown

	_, _, err = NewStore(claimant).Claim(ctx, "env-1", Allocation{Name: "web", Kind: "stack", Ref: "late", Path: "/srv/data/web"})
	if fired != 1 {
		t.Fatalf("the rival must commit once between the read and the write, fired %d times", fired)
	}
	var taken *NameTakenError
	if !errors.As(err, &taken) || taken.Owner.Ref != "rival" {
		t.Fatalf("want NameTakenError owned by the rival after the retry, got %v", err)
	}
}

func TestResolverRootAndAllocate(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	var made []string
	r := &resolver{store: s, mkdir: func(_ context.Context, _, root, name string) error {
		made = append(made, root+"/"+name)
		return nil
	}}
	if root, err := r.Root(ctx, "env-1"); err != nil || root.Set {
		t.Fatalf("no row must mean no root, got %+v %v", root, err)
	}
	if _, err := r.Allocate(ctx, "env-1", dataroot.Allocation{Name: "web", Kind: "stack"}); err == nil {
		t.Fatal("allocating with no root set must fail")
	}
	mustPut(t, s, "env-1", "/srv/data", 12)
	root, err := r.Root(ctx, "env-1")
	if err != nil {
		t.Fatal(err)
	}
	if !root.Set || root.Path != "/srv/data" || root.GraceHours != 12 {
		t.Fatalf("got %+v", root)
	}
	p, err := r.Allocate(ctx, "env-1", dataroot.Allocation{Name: "web", Kind: "stack", Ref: "s1"})
	if err != nil || p != "/srv/data/web" || len(made) != 1 {
		t.Fatalf("got %q %v made=%v", p, err, made)
	}
	if _, err := r.Allocate(ctx, "env-1", dataroot.Allocation{Name: "web", Kind: "container", Ref: "c1"}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("want ErrNameTaken, got %v", err)
	}
}

func TestResolverReleasesAClaimWhoseFolderCannotBeMade(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	mustPut(t, s, "env-1", "/srv/data", 24)
	boom := errors.New("agent offline")
	r := &resolver{store: s, mkdir: func(context.Context, string, string, string) error { return boom }}
	if _, err := r.Allocate(ctx, "env-1", dataroot.Allocation{Name: "web", Kind: "stack"}); !errors.Is(err, boom) {
		t.Fatalf("want the mkdir error, got %v", err)
	}
	r.mkdir = func(context.Context, string, string, string) error { return nil }
	if _, err := r.Allocate(ctx, "env-1", dataroot.Allocation{Name: "web", Kind: "stack"}); err != nil {
		t.Fatalf("a failed mkdir must not leave the name claimed: %v", err)
	}
	r.mkdir = nil
	if _, err := r.Allocate(ctx, "env-1", dataroot.Allocation{Name: "other", Kind: "stack"}); !errors.Is(err, ErrNoRunner) {
		t.Fatalf("want ErrNoRunner, got %v", err)
	}
}

func TestEveryAgentErrorCodeMapsToAMessage(t *testing.T) {
	for _, c := range []string{"not_absolute", "denied_path", "not_root_owned", "world_writable", "ancestor_unsafe", "not_directory",
		"missing", "not_writable", "not_mounted_in_agent", "symlink_in_path", "target_exists", "no_space", "checksum_mismatch",
		"old_copy_changed", "in_use", "unsupported"} {
		if got := CodeForAgent(c); got == ErrDataRootAgentFailed {
			t.Errorf("agent code %q has no module code", c)
		}
	}
	if CodeForAgent("made-up") != ErrDataRootAgentFailed {
		t.Error("an unknown agent code must fall back to agent_failed")
	}
}

func mustGet(t *testing.T, s *Store, envID string) Row {
	t.Helper()
	row, err := s.Get(context.Background(), envID)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func mustPut(t *testing.T, s *Store, envID, root string, grace int) {
	t.Helper()
	if _, err := s.Put(context.Background(), envID, root, grace); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseKindTouchesOnlyALiveRowOfThatKind(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	if _, _, err := s.Claim(ctx, "env-1", Allocation{Name: "web", Kind: "stack", Ref: "s1", Path: "/srv/data/web"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ReleaseKind(ctx, "env-1", "container", "web"); err != nil || ok {
		t.Fatalf("another kind released the row: %v %v", ok, err)
	}
	if ok, err := s.ReleaseKind(ctx, "env-1", "stack", "web"); err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	if ok, err := s.ReleaseKind(ctx, "env-1", "stack", "web"); err != nil || ok {
		t.Fatalf("a second release must report nothing live: %v %v", ok, err)
	}
}
