// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"database/sql"
	"io"
	"log/slog"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func mustExec(t *testing.T, database *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := database.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

// TestSourceWiringHonoursADenyOverride builds the fetcher the way the module does, over the real
// RBAC service. A user holding secrets.use through a role, with a deny override on it for env-a,
// is refused an ext:// reference in env-a: the save that approves it fails. In another
// environment the deny does not reach and the same user still approves.
func TestSourceWiringHonoursADenyOverride(t *testing.T) {
	f := newSourceFixture(t)
	if _, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: "bao-a", ProviderType: "demo_vault",
		EnvironmentID: "env-a", CredentialsSecretID: f.credsID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: "bao-b", ProviderType: "demo_vault",
		EnvironmentID: "env-b", CredentialsSecretID: f.credsID}); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(f.db); err != nil {
		t.Fatal(err)
	}
	mustExec(t, f.db, `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`)
	mustExec(t, f.db, `INSERT INTO roles (id, name, permissions) VALUES ('r-use', 'r-use', '["secrets.use"]')`)
	mustExec(t, f.db, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-1', 'u1', 'r-use', NULL)`)

	app := &router.AppDeps{DB: f.db, RBACService: rbac.NewService(f.db), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	fetcher := newSourcesHandler(app, &Handler{service: f.vault}).fetcher

	resA := func(id string) coresecrets.ExternalResource {
		return coresecrets.ExternalResource{Type: "stack", ID: id, EnvironmentID: "env-a"}
	}
	resB := coresecrets.ExternalResource{Type: "stack", ID: "stack-b1", EnvironmentID: "env-b"}
	if err := fetcher.ApproveExternal(as(t.Context(), "u1"), parse(t, "ext://bao-a/x"), resA("stack-a1")); err != nil {
		t.Fatalf("before the deny, a holder of secrets.use approves in env-a: %v", err)
	}

	mustExec(t, f.db, `INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, granted_by)
		VALUES ('d1', 'u1', 'secrets.use', 'deny', 'env-a', 'admin')`)

	err := fetcher.ApproveExternal(as(t.Context(), "u1"), parse(t, "ext://bao-a/x"), resA("stack-a2"))
	if reasonOf(err) != coresecrets.ReasonDenied {
		t.Fatalf("a user denied secrets.use on env-a saved an ext:// reference there: %v", err)
	}
	if err := fetcher.ApproveExternal(as(t.Context(), "u1"), parse(t, "ext://bao-b/x"), resB); err != nil {
		t.Fatalf("a deny on env-a must not refuse env-b: %v", err)
	}
}
