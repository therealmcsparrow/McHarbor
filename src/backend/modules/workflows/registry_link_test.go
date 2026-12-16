// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAllAuthorizer struct{}

func (allowAllAuthorizer) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// TestWorkflowRegistryResolvesLinkedPassword is the review's case: a registry
// whose password column was cleared by a link still hands a workflow pull the
// vault secret's value, follows a rotation, and names a deleted secret.
func TestWorkflowRegistryResolvesLinkedPassword(t *testing.T) {
	dir := t.TempDir()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "w.db")+"?_pragma=foreign_keys(1)")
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
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')",
		"INSERT INTO registries (id, name, url, username, password, is_default) VALUES ('reg1', 'ghcr', 'https://ghcr.io', 'bot', '', 1)",
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seeding %q: %v", stmt, err)
		}
	}
	ctx := t.Context()
	vault := secrets.NewService(database, enc, allowAllAuthorizer{})
	sec, _, err := vault.Create(ctx, "user1", "", secrets.CreateRequest{Name: "GHCR", Scope: secrets.ScopeGlobal, Value: "vault-v1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := vault.Link(ctx, "user1", secrets.LinkTarget{Table: "registries", RowID: "reg1", Field: "password", RowName: "ghcr"}, sec.ID); err != nil {
		t.Fatal(err)
	}
	svc := &Service{db: database, enc: enc}

	for _, id := range []string{"reg1", ""} {
		reg, err := svc.resolveConfiguredRegistry(ctx, id)
		if err != nil || reg == nil || reg.Password != "vault-v1" || reg.Username != "bot" {
			t.Fatalf("resolve(%q) = %+v %v, want the vault value", id, reg, err)
		}
	}

	if _, _, err := vault.Rotate(ctx, "user1", "", sec.ID, secrets.RotateRequest{Value: "vault-v2"}); err != nil {
		t.Fatal(err)
	}
	if reg, err := svc.resolveConfiguredRegistry(ctx, "reg1"); err != nil || reg.Password != "vault-v2" {
		t.Fatalf("after rotate = %+v %v, want vault-v2", reg, err)
	}

	if _, err := database.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("DELETE FROM secrets WHERE id = ?", sec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.resolveConfiguredRegistry(ctx, "reg1"); !errors.Is(err, secrets.ErrLinkedSecretMissing) {
		t.Fatalf("deleted secret: err = %v, want ErrLinkedSecretMissing", err)
	}
}
