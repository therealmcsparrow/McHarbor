// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

const runRolesMigration = "migrations/192_approvals_run_roles.sql"

// TestRunKeyReachesRolesCreatedFromATemplate: a role that holds account.self.manage gains
// approvals.run once and only once, a role without it does not, a malformed row is left alone,
// replaying changes nothing, and every statement runs on all four dialects.
func TestRunKeyReachesRolesCreatedFromATemplate(t *testing.T) {
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "run-roles.db"))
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
	execSQL(t, database, `DELETE FROM roles WHERE id IN ('r-self', 'r-has', 'r-none', 'r-bad')`)
	execSQL(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r-self', 'r-self', '["account.self.manage","containers.view"]')`)
	execSQL(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r-has', 'r-has', '["account.self.manage","approvals.run"]')`)
	execSQL(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r-none', 'r-none', '["containers.view"]')`)
	execSQL(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r-bad', 'r-bad', 'not json "account.self.manage"')`)

	script, err := migrationFiles.ReadFile(runRolesMigration)
	if err != nil {
		t.Fatalf("the migration is missing: %v", err)
	}
	read := func(id string) []string {
		t.Helper()
		var raw string
		if err := database.QueryRow(`SELECT permissions FROM roles WHERE id = ?`, id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var perms []string
		if json.Unmarshal([]byte(raw), &perms) != nil {
			return []string{raw}
		}
		return perms
	}
	count := func(perms []string) int {
		n := 0
		for _, p := range perms {
			if p == string(PermApprovalsRun) {
				n++
			}
		}
		return n
	}

	for pass := 1; pass <= 2; pass++ {
		execSQL(t, database, string(script))
		if got := read("r-self"); count(got) != 1 || !slices.Contains(got, "containers.view") {
			t.Fatalf("pass %d: r-self = %v, want approvals.run once beside its other keys", pass, got)
		}
		if got := read("r-has"); count(got) != 1 {
			t.Fatalf("pass %d: r-has = %v, want approvals.run still once", pass, got)
		}
		if got := read("r-none"); count(got) != 0 {
			t.Fatalf("pass %d: r-none = %v, want no approvals.run without account.self.manage", pass, got)
		}
		if got := read("r-bad"); len(got) != 1 || got[0] != `not json "account.self.manage"` {
			t.Fatalf("pass %d: a malformed role changed: %v", pass, got)
		}
	}

	for _, driver := range []db.Driver{db.DriverPostgres, db.DriverMySQL, db.DriverMSSQL} {
		for _, stmt := range db.SplitStatements(string(script)) {
			if got := db.ClassifyStatement(driver, stmt); got != db.ExecuteStatement {
				t.Errorf("the migration would not execute on %s (action %d)", driver, got)
			}
			translated := strings.ToLower(db.TranslateStatement(driver, stmt))
			for _, sqliteOnly := range []string{"json_each(", "json_group_array(", "json_type("} {
				if strings.Contains(translated, sqliteOnly) {
					t.Errorf("%s keeps the SQLite-only %s:\n%s", driver, sqliteOnly, translated)
				}
			}
		}
	}
}
