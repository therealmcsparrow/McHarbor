// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"strings"
	"testing"
)

// TestOnlyAdminAndSecurityRotateKeys pins who may rotate the encryption keys out of the box, and
// that the migration leaves a role someone already named "Security" alone.
func TestOnlyAdminAndSecurityRotateKeys(t *testing.T) {
	database, _ := migratedDB(t)
	rows, err := database.Query(`SELECT id, permissions, is_system FROM roles ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	var holders []string
	for rows.Next() {
		var id, permissions string
		var system bool
		if err := rows.Scan(&id, &permissions, &system); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(permissions, `"encryption.rotate"`) || strings.Contains(permissions, `"*"`) {
			holders = append(holders, id)
		}
		if id == "role_security" && (!system || permissions != `["encryption.rotate","settings.view"]`) {
			t.Errorf("role_security: system=%v permissions=%s", system, permissions)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(holders, " "); got != "role_admin role_security" {
		t.Errorf("roles that may rotate keys: %q", got)
	}

	script, err := migrationFiles.ReadFile("migrations/186_security_role.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE roles SET id = 'mine', is_system = 0, permissions = '["images.view"]' WHERE id = 'role_security'`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(string(script)); err != nil {
		t.Fatalf("a role named Security must not break the migration: %v", err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM roles WHERE name = 'Security' AND id = 'mine' AND permissions = '["images.view"]'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Error("the migration changed a role the operator made")
	}
}
