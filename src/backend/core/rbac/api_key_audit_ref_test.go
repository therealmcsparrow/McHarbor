// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

// TestAPIKeyPrincipalNamesTheKeyOnTheAuditRow checks the audit row of an API-key request
// names the key, which used to depend on router.New installing a package-level resolver.
func TestAPIKeyPrincipalNamesTheKeyOnTheAuditRow(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "ref.db"))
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
	r := httptest.NewRequest("POST", "/api/volumes", nil)
	r = r.WithContext(WithAPIKey(r.Context(), &APIKeyPrincipal{KeyID: "key-9", Name: "ci"}))
	audit.NewLogger(database, "s").Log(r, audit.Entry{Action: "create", EntityType: "volume", EntityName: "v"})

	var id, name sql.NullString
	if err := database.QueryRow(`SELECT api_key_id, api_key_name FROM audit_logs WHERE entity_name = 'v'`).Scan(&id, &name); err != nil {
		t.Fatal(err)
	}
	if id.String != "key-9" || name.String != "ci" {
		t.Fatalf("row names key %q/%q, want key-9/ci", id.String, name.String)
	}
}
