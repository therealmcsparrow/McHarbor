// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/dialectaudit"

	_ "modernc.org/sqlite"
)

var sealTables = []string{TableConfig, TableEnvelopes, TableNodeState, TableSessions, TableSubmissions}

func migratedDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() }) //nolint:errcheck,gosec // test teardown
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return database
}

// names runs a one-column pragma query for table and returns the values.
func names(t *testing.T, database *sql.DB, query, table string) []string {
	t.Helper()
	rows, err := database.Query(query, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close() //nolint:errcheck // test teardown
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestSealTablesMigrate guards the schema rules: the tables exist empty after migration, each has
// id, created_at and updated_at, and every foreign key leads an index.
func TestSealTablesMigrate(t *testing.T) {
	database := migratedDB(t)
	for _, table := range sealTables {
		cols := names(t, database, `SELECT name FROM pragma_table_info(?)`, table)
		if len(cols) == 0 {
			t.Fatalf("%s was not created", table)
		}
		for _, want := range []string{"id", "created_at", "updated_at"} {
			if !slices.Contains(cols, want) {
				t.Errorf("%s has no %s column", table, want)
			}
		}
		var n int
		// SQL identifier: table comes from the fixed sealTables list above.
		if err := database.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows, %v; want empty", table, n, err)
		}

		for _, c := range names(t, database, `SELECT "from" FROM pragma_foreign_key_list(?)`, table) {
			var indexed int
			err := database.QueryRow(`SELECT COUNT(*) FROM pragma_index_list(?) il
				JOIN pragma_index_info(il.name) ii WHERE ii.seqno = 0 AND ii.name = ?`, table, c).Scan(&indexed)
			if err != nil || indexed == 0 {
				t.Errorf("%s.%s is a foreign key without a leading index (%v)", table, c, err)
			}
		}
	}
	var state string
	if err := database.QueryRow(`SELECT dflt_value FROM pragma_table_info('seal_config') WHERE name = 'state'`).Scan(&state); err != nil || state != "'disabled'" {
		t.Fatalf("seal_config.state default = %q, %v; want 'disabled'", state, err)
	}
}

// TestSealMigrationsAreDialectNeutral holds the seal migrations to the MySQL/MSSQL/Postgres audit
// internal/modules applies to module migrations, which does not link this package.
func TestSealMigrationsAreDialectNeutral(t *testing.T) {
	names, err := db.ModuleMigrations.Names()
	if err != nil {
		t.Fatal(err)
	}
	var ours []string
	for _, n := range names {
		if strings.HasPrefix(n, MigrationOwner+"/") {
			ours = append(ours, n)
		}
	}
	if len(ours) == 0 {
		t.Fatal("no unseal migrations are registered")
	}
	for _, driver := range dialectaudit.ExternalDrivers {
		for _, name := range ours {
			body, err := db.MigrationSQL(name)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range dialectaudit.Survivors(driver, body) {
				t.Errorf("%s: %s survives translation in %s:\n%s", driver, f.Construct, name, f.Statement)
			}
		}
	}
}
