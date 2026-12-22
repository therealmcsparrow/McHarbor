// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	_ "modernc.org/sqlite"
)

func openTemplateTarget(t *testing.T, name string) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), name)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func schemaAndLedger(t *testing.T, database *sql.DB) (objects []string, ledger []string, seq map[string]int64) {
	t.Helper()
	rows, err := database.Query("SELECT type || ':' || name || ':' || IFNULL(sql, '') FROM sqlite_master ORDER BY type, name")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		objects = append(objects, s)
	}
	_ = rows.Close()
	lrows, err := database.Query("SELECT name FROM schema_migrations ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	for lrows.Next() {
		var s string
		if err := lrows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		ledger = append(ledger, s)
	}
	_ = lrows.Close()
	seq = map[string]int64{}
	srows, err := database.Query("SELECT name, seq FROM sqlite_sequence")
	if err != nil {
		t.Fatal(err)
	}
	for srows.Next() {
		var n string
		var v int64
		if err := srows.Scan(&n, &v); err != nil {
			t.Fatal(err)
		}
		seq[n] = v
	}
	_ = srows.Close()
	return objects, ledger, seq
}

// TestTemplateCloneMatchesMigrations proves a database filled from the template is the same
// schema, ledger and AUTOINCREMENT state as one built file by file, and stays independent.
func TestTemplateCloneMatchesMigrations(t *testing.T) {
	ctx := context.Background()
	slow := openTemplateTarget(t, "slow.db")
	if err := migrateContext(ctx, slow, DriverSQLite); err != nil {
		t.Fatal(err)
	}
	cloned := openTemplateTarget(t, "cloned.db")
	did, err := cloneTemplateSchema(ctx, cloned, DriverSQLite)
	if err != nil || !did {
		t.Fatalf("clone: did=%v err=%v", did, err)
	}
	if err := MigrateContext(ctx, cloned, DriverSQLite); err != nil {
		t.Fatalf("re-running Migrate on a clone must be a no-op: %v", err)
	}
	so, sl, ss := schemaAndLedger(t, slow)
	co, cl, cs := schemaAndLedger(t, cloned)
	if !reflect.DeepEqual(so, co) || !reflect.DeepEqual(sl, cl) || !reflect.DeepEqual(ss, cs) {
		t.Fatal("cloned database differs from the migrated one")
	}

	other := openTemplateTarget(t, "other.db")
	if err := MigrateContext(ctx, other, DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := cloned.Exec("DELETE FROM schema_migrations"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := other.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil || n == 0 {
		t.Fatalf("a second clone shares state with the first: n=%d err=%v", n, err)
	}
}

// TestTemplateSkipsNonFreshDatabase keeps the file-by-file path for any database that already holds objects.
func TestTemplateSkipsNonFreshDatabase(t *testing.T) {
	d := openTemplateTarget(t, "used.db")
	if _, err := d.Exec("CREATE TABLE leftover (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	did, err := cloneTemplateSchema(context.Background(), d, DriverSQLite)
	if err != nil || did {
		t.Fatalf("a non-empty database must not be cloned over: did=%v err=%v", did, err)
	}
}
