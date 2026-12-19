// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestEnvImportAuthHonoursADenyOnSecretsKeys: the env import decides whether the caller may move
// values into the vault; a deny on secrets.manage must take that away.
func TestEnvImportAuthHonoursADenyOnSecretsKeys(t *testing.T) {
	svc := newListTestService(t)
	if err := rbac.UpsertCatalog(svc.db); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('ops', 'ops', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-ops', 'r-ops', '["*"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur2', 'ops', 'r-ops', NULL)`,
	} {
		if _, err := svc.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	h := &Handler{service: svc, app: &router.AppDeps{RBACService: rbac.NewService(svc.db)}}
	user := &auth.User{ID: "ops", Username: "ops"}

	got, err := h.envImportAuth(context.Background(), user, "envAAA")
	if err != nil || !got.Vault {
		t.Fatalf("before a deny: %+v err=%v, want Vault true", got, err)
	}
	if _, err := svc.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'ops', 'secrets.manage', 'deny', 'ops')`); err != nil {
		t.Fatal(err)
	}
	got, err = h.envImportAuth(context.Background(), user, "envAAA")
	if err != nil || got.Vault {
		t.Fatalf("with a deny on secrets.manage: %+v err=%v, want Vault false", got, err)
	}
}

// TestStackEnvRevealHonoursADenyOnStacksManage: ?reveal=true is gated in the handler on
// stacks.manage, and that check used to read roles only, so a user denied stacks.manage
// still saw every credential in the stack.
func TestStackEnvRevealHonoursADenyOnStacksManage(t *testing.T) {
	svc := newListTestService(t)
	seedStack(t, svc, "s1", "web", false)
	if err := svc.saveEnvVars(context.Background(), "s1", map[string]string{"DB_PASSWORD": "hunter2hunter2"}); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(svc.db); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('ops', 'ops', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-ops', 'r-ops', '["stacks.view","stacks.manage"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur2', 'ops', 'r-ops', 'envAAA')`,
	} {
		if _, err := svc.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	h := &Handler{service: svc, app: &router.AppDeps{
		Config:      &config.Config{Secret: stackPinnedSecret},
		RBACService: rbac.NewService(svc.db),
		AuditLog:    audit.NewLogger(svc.db, ""),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}}
	r := chi.NewRouter()
	r.Get("/stacks/{name}/env-vars", h.HandleGetEnvVars)
	reveal := func() int {
		req := httptest.NewRequest(http.MethodGet, "/stacks/web/env-vars?env=envAAA&reveal=true", nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "ops", Username: "ops"}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := reveal(); got != http.StatusOK {
		t.Fatalf("reveal before any deny: HTTP %d, want 200", got)
	}
	if _, err := svc.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'ops', 'stacks.manage', 'deny', 'admin')`); err != nil {
		t.Fatalf("seed deny: %v", err)
	}
	if got := reveal(); got != http.StatusForbidden {
		t.Fatalf("reveal with a deny on stacks.manage: HTTP %d, want 403", got)
	}
}
