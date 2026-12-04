// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// grantFixture is a policy administrator ("lead") who holds rbac.policies.manage and
// containers.view but not containers.manage, plus the handler under test.
type grantFixture struct {
	db       *sql.DB
	h        *Handler
	policies *rbac.PolicyService
}

func newGrantFixture(t *testing.T) *grantFixture {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "grant.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Logf("closing database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('lead', 'lead', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r_lead', 'r_lead', '["rbac.policies.view","rbac.policies.manage","containers.view"]')`,
		`INSERT INTO user_roles (id, user_id, role_id) VALUES ('ur1', 'lead', 'r_lead')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	policies := rbac.NewPolicyService(database)
	app := &router.AppDeps{DB: database, Logger: slog.Default(), AuditLog: audit.NewLogger(database, "s"), RBACService: rbac.NewService(database)}
	return &grantFixture{db: database, h: &Handler{app: app, service: policies, logger: slog.Default()}, policies: policies}
}

func (f *grantFixture) call(t *testing.T, handler http.HandlerFunc, method, id string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api/rbac/policies/"+id, bytes.NewReader(raw))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: "lead", Username: "lead"})
	rec := httptest.NewRecorder()
	handler(rec, req.WithContext(ctx))
	var env map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return rec, env
}

func (f *grantFixture) seed(t *testing.T, effect string, enabled bool, perms ...string) string {
	t.Helper()
	p, err := f.policies.Create(context.Background(), rbac.CreateInput{
		Name: fmt.Sprintf("%s-%t-%v", effect, enabled, perms), Effect: effect, Expression: "true", Priority: 10, Enabled: enabled, Permissions: perms, CreatedBy: "lead",
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func input(effect string, enabled bool, perms ...string) PolicyInput {
	return PolicyInput{Name: "p-" + effect, Effect: effect, Expression: "true", Priority: 10, Enabled: enabled, Permissions: perms}
}

func expectRefusal(t *testing.T, name string, rec *httptest.ResponseRecorder, env map[string]any, key string) {
	t.Helper()
	if rec.Code != http.StatusForbidden || env["code"] != string(ErrRBACPolicyGrantNotHeld) {
		t.Fatalf("%s: got %d %v, want 403 %s", name, rec.Code, env, ErrRBACPolicyGrantNotHeld)
	}
	data, _ := env["data"].(map[string]any)
	if data["permission"] != key || data["reason"] != "grant_not_held" {
		t.Fatalf("%s: refusal data %v, want permission %s", name, data, key)
	}
	if _, has := env["detail"]; has {
		t.Fatalf("%s: a 403 must carry no detail: %v", name, env)
	}
}

// TestPolicyEditorCannotGrantWhatTheAuthorDoesNotHold applies the config-as-code rule to
// the interactive editor: create, update, enable and delete are refused with the missing key
// named, and nothing is written; changes that need no key the author lacks go through.
func TestPolicyEditorCannotGrantWhatTheAuthorDoesNotHold(t *testing.T) {
	f := newGrantFixture(t)
	seeded, err := f.policies.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	rec, env := f.call(t, f.h.HandleCreate, http.MethodPost, "", input("allow", true, "containers.view", "containers.manage"))
	expectRefusal(t, "create allow", rec, env, "containers.manage")
	if list, err := f.policies.List(context.Background()); err != nil || len(list) != len(seeded) {
		t.Fatalf("a refused create wrote %d policies", len(list)-len(seeded))
	}
	rec, env = f.call(t, f.h.HandleCreate, http.MethodPost, "", input("allow", false, "containers.manage"))
	expectRefusal(t, "create disabled allow", rec, env, "containers.manage")

	if rec, env = f.call(t, f.h.HandleCreate, http.MethodPost, "", input("allow", true, "containers.view")); rec.Code != http.StatusCreated {
		t.Fatalf("create allow on a held key: %d %v", rec.Code, env)
	}
	if rec, env = f.call(t, f.h.HandleCreate, http.MethodPost, "", PolicyInput{Name: "d", Effect: "deny", Expression: "true", Priority: 5, Enabled: true, Permissions: []string{"containers.manage"}}); rec.Code != http.StatusCreated {
		t.Fatalf("create deny (narrows only): %d %v", rec.Code, env)
	}

	allowID := f.seed(t, "allow", false, "containers.manage")
	rec, env = f.call(t, f.h.HandleToggleEnable, http.MethodPost, allowID, ToggleEnableRequest{Enabled: true})
	expectRefusal(t, "enable allow", rec, env, "containers.manage")
	if p, err := f.policies.Get(context.Background(), allowID); err != nil || p.Enabled {
		t.Fatal("a refused enable switched the policy on")
	}

	heldID := f.seed(t, "allow", true, "containers.view")
	rec, env = f.call(t, f.h.HandleUpdate, http.MethodPut, heldID, input("allow", true, "containers.view", "containers.manage"))
	expectRefusal(t, "widen allow", rec, env, "containers.manage")

	denyID := f.seed(t, "deny", true, "containers.manage")
	rec, env = f.call(t, f.h.HandleDelete, http.MethodDelete, denyID, nil)
	expectRefusal(t, "delete enabled deny", rec, env, "containers.manage")
	if _, err := f.policies.Get(context.Background(), denyID); err != nil {
		t.Fatalf("a refused delete removed the deny: %v", err)
	}
}

// TestPolicyGrantNeedsTheKeyGlobally: an author who holds a key on one environment only
// may not write a policy that grants it, because a policy applies everywhere.
func TestPolicyGrantNeedsTheKeyGlobally(t *testing.T) {
	f := newGrantFixture(t)
	for _, q := range []string{
		`INSERT INTO environments (id, name) VALUES ('env-anything', 'scoped')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r_env', 'r_env', '["containers.manage"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur2', 'lead', 'r_env', 'env-anything')`,
	} {
		if _, err := f.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	rec, env := f.call(t, f.h.HandleCreate, http.MethodPost, "", input("allow", true, "containers.manage"))
	expectRefusal(t, "create allow with an environment-scoped grant", rec, env, "containers.manage")
}

// TestPaddedResourceTypeCannotSwitchADenyOff is the reviewer's bypass, closed: an update that
// sets a deny's resource type to " " is judged as no rule change, so it must also be stored as
// no rule change, and the deny keeps applying to every resource type.
func TestPaddedResourceTypeCannotSwitchADenyOff(t *testing.T) {
	f := newGrantFixture(t)
	ctx := context.Background()
	p, err := f.policies.Create(ctx, rbac.CreateInput{Name: "block-manage", Effect: "deny", Expression: "true", Priority: 5,
		Enabled: true, Permissions: []string{"containers.manage"}, CreatedBy: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	in := PolicyInput{Name: "block-manage", Effect: "deny", ResourceType: " ", Expression: "true", Priority: 5, Enabled: true, Permissions: []string{"containers.manage"}}
	if rec, env := f.call(t, f.h.HandleUpdate, http.MethodPut, p.ID, in); rec.Code != http.StatusOK {
		t.Fatalf("a no-op update: %d %v", rec.Code, env)
	}
	got, err := f.policies.Get(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ResourceType != "" || !got.Enabled || got.Effect != "deny" {
		t.Fatalf("stored %+v; the deny must still cover every resource type", got)
	}
	in.ResourceType = "container "
	rec, env := f.call(t, f.h.HandleUpdate, http.MethodPut, p.ID, in)
	expectRefusal(t, "narrowing a deny to one resource type", rec, env, "containers.manage")
}

// TestRenameCannotMoveAnAllowAheadOfADeny is the reviewer's second bypass, closed: renaming an
// allow needs no key, so at equal priority the deny must decide whatever either is called.
func TestRenameCannotMoveAnAllowAheadOfADeny(t *testing.T) {
	f := newGrantFixture(t)
	ctx := context.Background()
	if _, err := f.policies.Create(ctx, rbac.CreateInput{Name: "b-deny", Effect: "deny", Expression: "true", Priority: 10, Enabled: true, Permissions: []string{"containers.manage"}, CreatedBy: "admin"}); err != nil {
		t.Fatal(err)
	}
	allow, err := f.policies.Create(ctx, rbac.CreateInput{Name: "c-allow", Effect: "allow", Expression: "true", Priority: 10, Enabled: true, Permissions: []string{"containers.manage"}, CreatedBy: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	in := PolicyInput{Name: "a-allow", Effect: "allow", Expression: "true", Priority: 10, Enabled: true, Permissions: []string{"containers.manage"}}
	if rec, env := f.call(t, f.h.HandleUpdate, http.MethodPut, allow.ID, in); rec.Code != http.StatusOK {
		t.Fatalf("a rename needs no key: %d %v", rec.Code, env)
	}
	after, err := f.policies.LoadActiveForPermission(ctx, "containers.manage")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 2 || after[0].Effect != "deny" {
		t.Fatalf("evaluation order after the rename: %+v, want the deny first", after)
	}
}
