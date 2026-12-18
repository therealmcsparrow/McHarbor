// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// TestSecretsUseInManagePresets pins that every role preset able to manage secrets can also link
// them, that no other preset gains the key, and that running the migration again changes nothing.
func TestSecretsUseInManagePresets(t *testing.T) {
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

	read := func() map[string][]string {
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
			if err := json.Unmarshal([]byte(raw), &perms); err != nil {
				t.Fatalf("preset %s permissions %q: %v", key, raw, err)
			}
			out[key] = perms
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}

	presets := read()
	manage := 0
	for key, perms := range presets {
		hasManage := slices.Contains(perms, "secrets.manage")
		uses := 0
		for _, p := range perms {
			if p == "secrets.use" {
				uses++
			}
		}
		if hasManage {
			manage++
			if uses != 1 {
				t.Errorf("preset %s holds secrets.manage but secrets.use %d times, want 1", key, uses)
			}
		} else if uses != 0 {
			t.Errorf("preset %s lacks secrets.manage but holds secrets.use", key)
		}
	}
	if manage == 0 {
		t.Fatal("no preset holds secrets.manage; the test would prove nothing")
	}

	script, err := migrationFiles.ReadFile("migrations/180_secrets_use_presets.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(string(script)); err != nil {
		t.Fatalf("second run: %v", err)
	}
	again := read()
	for key, perms := range presets {
		if !slices.Equal(perms, again[key]) {
			t.Errorf("running the migration twice changed preset %s: %v -> %v", key, perms, again[key])
		}
	}
}

// TestSecretsUseMigrationSkipsMalformedPresets pins that a preset row whose permissions are not
// valid JSON no longer aborts the migration, and is left as it was.
func TestSecretsUseMigrationSkipsMalformedPresets(t *testing.T) {
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "malformed.db"))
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
	for id, raw := range map[string]string{"p_bad": `not json`, "p_obj": `{"secrets.manage":true}`} {
		if _, err := database.Exec(
			`INSERT INTO role_presets (id, key, name, permissions) VALUES (?, ?, ?, ?)`, id, id, id, raw,
		); err != nil {
			t.Fatal(err)
		}
	}
	script, err := migrationFiles.ReadFile("migrations/180_secrets_use_presets.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(string(script)); err != nil {
		t.Fatalf("a malformed preset aborted the migration: %v", err)
	}
	for id, want := range map[string]string{"p_bad": `not json`, "p_obj": `{"secrets.manage":true}`} {
		var got string
		if err := database.QueryRow(`SELECT permissions FROM role_presets WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("preset %s changed: %q -> %q", id, want, got)
		}
	}
}

// TestSecretsUseGrantedToExistingRoles pins that roles rows, which runtime authorization reads
// instead of role_presets, gain secrets.use exactly once when they hold secrets.manage.
func TestSecretsUseGrantedToExistingRoles(t *testing.T) {
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "roles.db"))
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

	seed := map[string]string{
		"role_t_manager": `["containers.view","secrets.manage"]`,
		"role_t_viewer":  `["containers.view","secrets.view"]`,
		"role_t_wild":    `["*"]`,
		"role_t_object":  `{}`,
	}
	for id, perms := range seed {
		if _, err := database.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, id, id, perms); err != nil {
			t.Fatal(err)
		}
	}

	script, err := migrationFiles.ReadFile("migrations/180_secrets_use_presets.sql")
	if err != nil {
		t.Fatal(err)
	}
	read := func(id string) string {
		var raw string
		if err := database.QueryRow(`SELECT permissions FROM roles WHERE id = ?`, id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	count := func(id string) int {
		var perms []string
		if err := json.Unmarshal([]byte(read(id)), &perms); err != nil {
			return 0
		}
		n := 0
		for _, p := range perms {
			if p == "secrets.use" {
				n++
			}
		}
		return n
	}

	for run := 1; run <= 2; run++ {
		if _, err := database.Exec(string(script)); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if got := count("role_t_manager"); got != 1 {
			t.Errorf("run %d: manager role holds secrets.use %d times, want 1", run, got)
		}
		for _, id := range []string{"role_t_viewer", "role_t_wild", "role_t_object"} {
			if got := count(id); got != 0 {
				t.Errorf("run %d: role %s gained secrets.use", run, id)
			}
			if read(id) != seed[id] {
				t.Errorf("run %d: role %s changed: %s -> %s", run, id, seed[id], read(id))
			}
		}
	}
}
