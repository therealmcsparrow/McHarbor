// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

const grantMigration = "volumes/001_volume_files_grants.sql"

func newMigratedDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "v.db")+"?_pragma=foreign_keys(1)")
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
	return database
}

func permsOf(t *testing.T, database *sql.DB, table, id string) []string {
	t.Helper()
	var raw string
	if err := database.QueryRow(`SELECT permissions FROM `+table+` WHERE id = ?`, id).Scan(&raw); err != nil { // SQL identifier: table is a test constant
		t.Fatal(err)
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func rerunGrant(t *testing.T, database *sql.DB) {
	t.Helper()
	if _, err := database.Exec(`DELETE FROM schema_migrations WHERE name = ?`, grantMigration); err != nil {
		t.Fatal(err)
	}
	if err := db.ModuleMigrations.Apply(t.Context(), database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
}

// TestGrantFollowsViewAndManage: volumes.browse reaches every role and preset holding
// volumes.view, volumes.write every one holding volumes.manage, and nothing else; a second run
// adds no duplicate.
func TestGrantFollowsViewAndManage(t *testing.T) {
	database := newMigratedDB(t)
	for _, r := range []struct{ id, perms string }{
		{"r-view", `["volumes.view"]`},
		{"r-manage", `["volumes.view","volumes.manage"]`},
		{"r-manage-only", `["volumes.manage"]`},
		{"r-images", `["images.view"]`},
		{"r-broken", `not json`},
	} {
		if _, err := database.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, r.id, r.id, r.perms); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(`INSERT INTO role_presets (id, key, name, permissions) VALUES ('p-broken', 'p-broken', 'p-broken', 'not json')`); err != nil {
		t.Fatal(err)
	}
	rerunGrant(t, database)
	rerunGrant(t, database)
	var preset string
	if err := database.QueryRow(`SELECT permissions FROM role_presets WHERE id = 'p-broken'`).Scan(&preset); err != nil || preset != "not json" {
		t.Fatalf("a preset with unparseable permissions was rewritten: %q %v", preset, err)
	}

	cases := []struct {
		id            string
		browse, write bool
	}{
		{"r-view", true, false},
		{"r-manage", true, true},
		{"r-manage-only", false, true},
		{"r-images", false, false},
	}
	for _, c := range cases {
		got := permsOf(t, database, "roles", c.id)
		if slices.Contains(got, "volumes.browse") != c.browse || slices.Contains(got, "volumes.write") != c.write {
			t.Errorf("%s: %v; want browse=%v write=%v", c.id, got, c.browse, c.write)
		}
		seen := map[string]int{}
		for _, p := range got {
			seen[p]++
			if seen[p] > 1 {
				t.Errorf("%s: %s granted twice: %v", c.id, p, got)
			}
		}
	}
	var raw string
	if err := database.QueryRow(`SELECT permissions FROM roles WHERE id = 'r-broken'`).Scan(&raw); err != nil || raw != "not json" {
		t.Fatalf("a role with unparseable permissions was rewritten: %q %v", raw, err)
	}

	var missing int
	if err := database.QueryRow(`SELECT COUNT(*) FROM role_presets
		WHERE json_valid(permissions) AND ((EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'volumes.view')
		       AND NOT EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'volumes.browse'))
		   OR (EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'volumes.manage')
		       AND NOT EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'volumes.write')))`).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != 0 {
		t.Fatalf("%d presets hold volumes.view or volumes.manage without the matching file key", missing)
	}
}
