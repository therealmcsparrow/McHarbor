// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestMyPermissionsKind: a service principal reads "service", everyone else "user", so a
// client can tell whether the key it holds belongs to an unattended account. The handler
// answers with two response types (an inline struct for the synthetic system user, and
// MyPermissionsView for everyone else, which may carry environments), and both must carry
// kind and features.
func TestMyPermissionsKind(t *testing.T) {
	h, grant := myPermissionsFixture(t)
	for _, id := range []string{"svc1", "svc2", "wild"} {
		kind := "user"
		if id != "wild" {
			kind = "service"
		}
		if _, err := h.app.DB.Exec(`INSERT INTO users (id, username, email, password_hash, principal_kind, created_at, updated_at)
			VALUES (?, ?, ?, 'x', ?, 'now', 'now')`, id, id, id+"@example.test", kind); err != nil {
			t.Fatal(err)
		}
	}
	// u1 holds a role on one environment, so its answer carries the environments map too.
	grant("scoped", "containers.view", "env-1")
	give := func(userID, roleID, perm, env string) {
		t.Helper()
		var e any
		if env != "" {
			e = env
		}
		if _, err := h.app.DB.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, roleID, roleID, `["`+perm+`"]`); err != nil {
			t.Fatal(err)
		}
		if _, err := h.app.DB.Exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES (?, ?, ?, ?)`, "ur-"+roleID, userID, roleID, e); err != nil {
			t.Fatal(err)
		}
	}
	give("svc2", "svc2-scoped", "containers.view", "env-1")
	give("wild", "wild-all", "*", "")

	keyed := func(p *rbac.APIKeyPrincipal) func(context.Context) context.Context {
		return func(ctx context.Context) context.Context { return rbac.WithAPIKey(ctx, p) }
	}
	key := &rbac.APIKeyPrincipal{KeyID: "k1", Name: "k1", Scopes: []rbac.Permission{"containers.view"}}

	cases := []struct {
		name         string
		user         string
		ctx          func(context.Context) context.Context
		kind         string
		wantEnvs     bool
		wantWildcard bool
	}{
		{name: "human session", user: "u1", kind: "user", wantEnvs: true},
		{name: "user key", user: "u1", ctx: keyed(key), kind: "user", wantEnvs: true},
		{name: "service principal", user: "svc1", kind: "service"},
		{name: "service key", user: "svc1", ctx: keyed(key), kind: "service"},
		{name: "service principal with an environment role", user: "svc2", kind: "service", wantEnvs: true},
		{name: "wildcard user", user: "wild", kind: "user", wantWildcard: true},
		{name: "system user", user: "system", kind: "user", wantWildcard: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/auth/me/permissions", nil)
			ctx := context.WithValue(req.Context(), coreauth.UserContextKey, &coreauth.User{ID: tc.user})
			if tc.ctx != nil {
				ctx = tc.ctx(ctx)
			}
			rec := httptest.NewRecorder()
			h.HandleMyPermissions(rec, req.WithContext(ctx))
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d, body %s", rec.Code, rec.Body)
			}
			var raw struct {
				Data map[string]any `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if kind, ok := raw.Data["kind"].(string); !ok || kind != tc.kind {
				t.Errorf("kind = %q (present=%v), want %q; body %s", kind, ok, tc.kind, rec.Body)
			}
			features, _ := raw.Data["features"].([]any)
			if len(features) != 1 || !slices.Contains(features, any("approvals.on_behalf")) {
				t.Errorf("features = %v, want [approvals.on_behalf] beside kind; body %s", features, rec.Body)
			}
			if wildcard, _ := raw.Data["wildcard"].(bool); wildcard != tc.wantWildcard {
				t.Errorf("wildcard = %v, want %v", wildcard, tc.wantWildcard)
			}
			if _, has := raw.Data["environments"]; has != tc.wantEnvs {
				t.Errorf("environments present = %v, want %v; body %s", has, tc.wantEnvs, rec.Body)
			}
		})
	}
}
