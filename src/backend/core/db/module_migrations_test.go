// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"database/sql"
	"errors"
	"slices"
	"testing"
	"testing/fstest"

	_ "modernc.org/sqlite"
)

func migrationsFSFor(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for n, body := range files {
		out[n] = &fstest.MapFile{Data: []byte(body)}
	}
	return out
}

func ledgerDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown
	if _, err := database.Exec(migrationsDDLSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestModuleMigrationsEmptyRegistryAppliesNothing(t *testing.T) {
	r := NewModuleMigrationRegistry()
	names, err := r.Names()
	if err != nil || len(names) != 0 {
		t.Fatalf("names = %v, %v", names, err)
	}
	if err := r.Apply(t.Context(), ledgerDB(t), DriverSQLite); err != nil {
		t.Fatal(err)
	}
}

func TestModuleMigrationsOrderAndLedgerIdempotency(t *testing.T) {
	r := NewModuleMigrationRegistry()
	if err := r.RegisterModule("zeta", migrationsFSFor(map[string]string{
		"002_more.sql": "INSERT INTO zeta_t (id) VALUES ('b');",
		"001_init.sql": "CREATE TABLE zeta_t (id TEXT PRIMARY KEY);",
		"notes.txt":    "ignored",
	})); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterModule("alpha", migrationsFSFor(map[string]string{
		"001_init.sql": "CREATE TABLE alpha_t (id TEXT PRIMARY KEY);",
	})); err != nil {
		t.Fatal(err)
	}
	names, err := r.Names()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha/001_init.sql", "zeta/001_init.sql", "zeta/002_more.sql"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}
	database := ledgerDB(t)
	for range 2 {
		if err := r.Apply(t.Context(), database, DriverSQLite); err != nil {
			t.Fatalf("apply: %v", err)
		}
	}
	var rows, ledger int
	if err := database.QueryRow("SELECT COUNT(*) FROM zeta_t").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE name LIKE '%/%'").Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || ledger != 3 {
		t.Fatalf("after two runs: %d rows (want 1), %d ledger rows (want 3)", rows, ledger)
	}
}

func TestModuleMigrationsRefuseBadRegistrations(t *testing.T) {
	r := NewModuleMigrationRegistry()
	one := migrationsFSFor(map[string]string{"001.sql": "SELECT 1;"})
	if err := r.RegisterModule("dup", one); err != nil {
		t.Fatal(err)
	}
	var dup *DuplicateModuleMigrationsError
	if err := r.RegisterModule("dup", one); !errors.As(err, &dup) {
		t.Fatalf("second registration: %v", err)
	}
	if err := r.RegisterModule("a/b", one); !errors.Is(err, ErrBadModuleName) {
		t.Fatalf("slash in name: %v", err)
	}
	if err := r.RegisterModule("empty", migrationsFSFor(map[string]string{"x.txt": ""})); !errors.Is(err, ErrNoModuleMigrations) {
		t.Fatalf("no sql files: %v", err)
	}
}

// TestMigrateRunsModuleMigrationsAfterCore checks the host wiring: Migrate applies module files
// after the core set (a module table may reference a core one), and the health check's and the
// backup planner's name list and SQL lookup know the module's ledger names.
func TestMigrateRunsModuleMigrationsAfterCore(t *testing.T) {
	saved := ModuleMigrations
	t.Cleanup(func() { ModuleMigrations = saved })
	ModuleMigrations = NewModuleMigrationRegistry()
	body := "CREATE TABLE probe_items (id TEXT PRIMARY KEY, user_id TEXT REFERENCES users(id));\n" +
		"CREATE INDEX idx_probe_items_user_id ON probe_items(user_id);"
	if err := ModuleMigrations.RegisterModule("probe", migrationsFSFor(map[string]string{"001_init.sql": body})); err != nil {
		t.Fatal(err)
	}
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown
	if err := Migrate(database, DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var n int
	if err := database.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE name = 'probe/001_init.sql'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("ledger row count = %d, %v", n, err)
	}
	names, err := MigrationNames()
	if err != nil || !slices.Contains(names, "probe/001_init.sql") {
		t.Fatalf("MigrationNames misses the module file: %v", err)
	}
	if text, err := MigrationSQL("probe/001_init.sql"); err != nil || text != body {
		t.Fatalf("MigrationSQL = %q, %v", text, err)
	}
}
