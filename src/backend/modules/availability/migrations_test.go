// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// TestGrantReachesEveryContainersViewRole: the grant migration gives availability.view to
// every role and preset that holds containers.view, and to nothing else.
func TestGrantReachesEveryContainersViewRole(t *testing.T) {
	database := newTestDB(t)
	if _, err := database.Exec(`DELETE FROM schema_migrations WHERE name = 'availability/002_availability_view_grant.sql'`); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ id, perms string }{
		{"r-watch", `["containers.view","images.view"]`},
		{"r-images", `["images.view"]`},
	} {
		if _, err := database.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, r.id, r.id, r.perms); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.ModuleMigrations.Apply(t.Context(), database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	perms := func(table, id string) string {
		var p string
		if err := database.QueryRow(`SELECT permissions FROM `+table+` WHERE id = ?`, id).Scan(&p); err != nil { // SQL identifier: table is a test constant
			t.Fatal(err)
		}
		return p
	}
	if !strings.Contains(perms("roles", "r-watch"), `"availability.view"`) {
		t.Fatal("a role holding containers.view did not get availability.view")
	}
	if strings.Contains(perms("roles", "r-images"), "availability.view") {
		t.Fatal("a role without containers.view got availability.view")
	}
	var missing int
	if err := database.QueryRow(`SELECT COUNT(*) FROM role_presets
		WHERE EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'containers.view')
		  AND NOT EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'availability.view')`).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != 0 {
		t.Fatalf("%d presets hold containers.view without availability.view", missing)
	}
}
