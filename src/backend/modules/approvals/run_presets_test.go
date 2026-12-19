// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

const runPresetsMigration = "migrations/189_approvals_run_presets.sql"

// presetPermissions reads every role preset whose permissions are a JSON array.
func presetPermissions(t *testing.T, database *sql.DB) map[string][]string {
	t.Helper()
	rows, err := database.Query(`SELECT key, permissions FROM role_presets LIMIT 1000`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("closing rows: %v", err)
		}
	}()
	out := map[string][]string{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			t.Fatal(err)
		}
		var perms []string
		if json.Unmarshal([]byte(raw), &perms) == nil {
			out[key] = perms
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRunKeyIsInEveryTemplateThatHoldsSelfManage: every built-in role template able to manage its
// own account can also run its own approvals, so an API key issued to such a user needs no
// extra grant. A template without account.self.manage does not gain the key, a malformed row is
// left alone, and replaying the migration changes nothing.
func TestRunKeyIsInEveryTemplateThatHoldsSelfManage(t *testing.T) {
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "run-presets.db"))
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
	// Rows as an upgrading install holds them: the key is not there yet.
	execSQL(t, database, `UPDATE role_presets SET permissions = (
		SELECT json_group_array(value) FROM json_each(role_presets.permissions) WHERE value <> 'approvals.run')
		WHERE json_valid(permissions) AND json_type(permissions) = 'array'`)
	execSQL(t, database, `INSERT INTO role_presets (id, key, name, permissions) VALUES ('p_bare', 'p_bare', 'p_bare', '["containers.view"]')`)
	execSQL(t, database, `INSERT INTO role_presets (id, key, name, permissions) VALUES ('p_bad', 'p_bad', 'p_bad', 'not json')`)

	script, err := migrationFiles.ReadFile(runPresetsMigration)
	if err != nil {
		t.Fatalf("the migration is missing: %v", err)
	}
	check := func(stage string) map[string][]string {
		t.Helper()
		presets := presetPermissions(t, database)
		holders := 0
		for key, perms := range presets {
			n := 0
			for _, p := range perms {
				if p == string(PermApprovalsRun) {
					n++
				}
			}
			if slices.Contains(perms, "account.self.manage") {
				holders++
				if n != 1 {
					t.Errorf("%s: template %s holds account.self.manage but %s %d times, want 1", stage, key, PermApprovalsRun, n)
				}
			} else if n != 0 {
				t.Errorf("%s: template %s lacks account.self.manage but holds %s", stage, key, PermApprovalsRun)
			}
		}
		if holders == 0 {
			t.Fatalf("%s: no template holds account.self.manage; the test would prove nothing", stage)
		}
		return presets
	}

	execSQL(t, database, string(script))
	first := check("after migrating")
	execSQL(t, database, string(script))
	second := check("after a replay")
	for key, perms := range first {
		if !slices.Equal(perms, second[key]) {
			t.Errorf("replaying the migration changed template %s: %v -> %v", key, perms, second[key])
		}
	}
	var bad string
	if err := database.QueryRow(`SELECT permissions FROM role_presets WHERE key = 'p_bad'`).Scan(&bad); err != nil || bad != "not json" {
		t.Errorf("a malformed template changed: %q, %v", bad, err)
	}
}
