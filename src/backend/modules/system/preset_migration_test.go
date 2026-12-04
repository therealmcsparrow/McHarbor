// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package system

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

func presetPermissions(t *testing.T, database *sql.DB, key string) []string {
	t.Helper()
	var raw string
	if err := database.QueryRow(`SELECT permissions FROM role_presets WHERE key = ?`, key).Scan(&raw); err != nil {
		t.Fatalf("preset %s: %v", key, err)
	}
	var perms []string
	if err := json.Unmarshal([]byte(raw), &perms); err != nil {
		t.Fatalf("preset %s permissions %q: %v", key, raw, err)
	}
	return perms
}

func countOf(perms []string, key string) int {
	n := 0
	for _, p := range perms {
		if p == key {
			n++
		}
	}
	return n
}

// TestSystemViewPresetMigration pins who gets system.view out of the box: the two presets
// that run the platform, once, and not the read-only or identity presets.
func TestSystemViewPresetMigration(t *testing.T) {
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "presets.db"))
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

	for _, key := range []string{"operator", "platform_admin"} {
		if got := countOf(presetPermissions(t, database, key), "system.view"); got != 1 {
			t.Errorf("preset %s holds system.view %d times, want 1", key, got)
		}
	}
	for _, key := range []string{"viewer", "developer", "auditor", "security_admin"} {
		if slices.Contains(presetPermissions(t, database, key), "system.view") {
			t.Errorf("preset %s must not gain system.view", key)
		}
	}

	script, err := migrationFiles.ReadFile("migrations/001_system_view_presets.sql")
	if err != nil {
		t.Fatal(err)
	}
	before := presetPermissions(t, database, "operator")
	if _, err := database.Exec(string(script)); err != nil {
		t.Fatalf("second run: %v", err)
	}
	after := presetPermissions(t, database, "operator")
	if !slices.Equal(before, after) {
		t.Fatalf("running the migration twice changed the preset: %v -> %v", before, after)
	}
	if countOf(after, "system.view") != 1 {
		t.Fatalf("second run duplicated system.view: %v", after)
	}
}
