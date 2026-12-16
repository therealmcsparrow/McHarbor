// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

func newPluginSourceFixture(t *testing.T) (*PluginSource, *Service, *sql.DB) {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "r.db")+"?_pragma=foreign_keys(1)")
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
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(database, enc)
	return NewPluginSource(svc, audit.NewLogger(database, "k")), svc, database
}

func TestPluginSourceReadsTheRowAndDecryptsOnlyOnRequest(t *testing.T) {
	src, svc, _ := newPluginSourceFixture(t)
	reg, err := svc.Create(t.Context(), "", CreateRegistryInput{Name: "GitHub", URL: "https://ghcr.io", Username: "bot", Password: "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	if src.ViewPermission() != string(PermRegistryView) {
		t.Fatalf("view key = %q", src.ViewPermission())
	}
	url, name, found, err := src.RegistryByID(t.Context(), reg.ID)
	if err != nil || !found || url != "https://ghcr.io" || name != "GitHub" {
		t.Fatalf("RegistryByID = %q %q %v %v", url, name, found, err)
	}
	if _, _, found, err := src.RegistryByID(t.Context(), "nope"); err != nil || found {
		t.Fatalf("a missing row: found=%v err=%v", found, err)
	}
	user, pass, err := src.CredentialsByID(t.Context(), reg.ID)
	if err != nil || user != "bot" || pass != "s3cret" {
		t.Fatalf("CredentialsByID = %q %q %v", user, pass, err)
	}
	if _, _, err := src.CredentialsByID(t.Context(), "nope"); err == nil {
		t.Fatal("a missing row decrypted to an empty login instead of failing")
	}
}

func TestPluginSourceWritesOneAuditRowPerUse(t *testing.T) {
	src, _, database := newPluginSourceFixture(t)
	if err := src.RecordCredentialUse(t.Context(), "user-1", "env-a", "reg-1", "GitHub", "addon-lxc", "ct-1", "web"); err != nil {
		t.Fatal(err)
	}
	var action, entityType, entityID, entityName, userID, envID, severity, details string
	err := database.QueryRow(`SELECT action, entity_type, entity_id, entity_name, user_id, COALESCE(environment_id, ''), severity, details
		FROM audit_logs WHERE action = ? LIMIT 1`, actionCredentialsUse).
		Scan(&action, &entityType, &entityID, &entityName, &userID, &envID, &severity, &details)
	if err != nil {
		t.Fatalf("no audit row for the use: %v", err)
	}
	if action != "registry.credentials.use" || entityType != "registry" || entityID != "reg-1" || entityName != "GitHub" ||
		userID != "user-1" || envID != "env-a" || severity != "info" {
		t.Fatalf("row = %s %s %s %s %s %s %s", action, entityType, entityID, entityName, userID, envID, severity)
	}
	if !strings.Contains(details, "addon-lxc") || !strings.Contains(details, "ct-1") {
		t.Fatalf("details %q must name the plugin and the resource", details)
	}
	if strings.Contains(details, "s3cret") {
		t.Fatal("the audit row carries a secret")
	}
}

func TestPluginSourceRefusesAUseItCannotAudit(t *testing.T) {
	_, svc, _ := newPluginSourceFixture(t)
	src := NewPluginSource(svc, nil)
	err := src.RecordCredentialUse(t.Context(), "user-1", "env-a", "reg-1", "GitHub", "addon-lxc", "ct-1", "web")
	if err == nil {
		t.Fatal("a nil audit sink accepted a use, so the login would go out unrecorded")
	}
}
