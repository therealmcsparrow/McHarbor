// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// An external test package: it links every module for the full catalog, and
// internal/modules imports the governance package back.
package governance_test

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	// The keys this test reads are owned by modules and reach the catalog only when linked.
	_ "github.com/therealmcsparrow/mcharbor/internal/modules"
)

func openCatalogDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "g.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing the test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

// TestRoleTemplatesReferenceKnownKeys keeps the presets migration honest: every
// key a template grants must exist in the catalog, and all six must be present.
func TestRoleTemplatesReferenceKnownKeys(t *testing.T) {
	database := openCatalogDB(t)
	known := map[string]bool{}
	for _, e := range rbac.CatalogSeed() {
		known[string(e.Key)] = true
	}
	for _, key := range []string{"viewer", "operator", "developer", "auditor", "security_admin", "platform_admin"} {
		var raw string
		if err := database.QueryRow(`SELECT permissions FROM role_presets WHERE key = ?`, key).Scan(&raw); err != nil {
			t.Fatalf("preset %s: %v", key, err)
		}
		var perms []string
		if err := json.Unmarshal([]byte(raw), &perms); err != nil || len(perms) == 0 {
			t.Fatalf("preset %s permissions: %v", key, err)
		}
		for _, p := range perms {
			if !known[p] {
				t.Fatalf("preset %s grants unknown key %q", key, p)
			}
			if p == "*" {
				t.Fatalf("preset %s must not be a wildcard", key)
			}
		}
	}
	if _, err := os.Stat("../../core/db/migrations/093_governance.sql"); err != nil {
		t.Fatalf("migration file: %v", err)
	}
}
