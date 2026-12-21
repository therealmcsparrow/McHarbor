// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func newDenyListHarness(t *testing.T) (*Service, chi.Router) {
	t.Helper()
	svc := newListTestService(t)
	for _, n := range []struct{ id, name string }{{"s1", "web"}, {"s2", "api"}, {"s3", "db"}} {
		seedStack(t, svc, n.id, n.name, false)
	}
	if err := rbac.UpsertCatalog(svc.db); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('ops', 'ops', 'x')`,
		`INSERT INTO users (id, username, password_hash) VALUES ('one', 'one', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-view', 'r-view', '["stacks.view"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur1', 'ops', 'r-view', NULL)`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id, stack_name) VALUES ('ur2', 'one', 'r-view', 'envAAA', 'web')`,
	} {
		if _, err := svc.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	h := &Handler{service: svc, app: &router.AppDeps{
		RBACService: rbac.NewService(svc.db),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}}
	r := chi.NewRouter()
	r.Get("/stacks", h.HandleList)
	r.Post("/stacks/check-updates", h.HandleCheckImageUpdates)
	return svc, r
}

func callAs(t *testing.T, r chi.Router, userID, method, path, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: userID, Username: userID}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func listedNames(t *testing.T, raw []byte) []string {
	t.Helper()
	var env struct {
		Data []Stack `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decoding %s: %v", raw, err)
	}
	names := make([]string, 0, len(env.Data))
	for _, st := range env.Data {
		names = append(names, st.Name)
	}
	slices.Sort(names)
	return names
}

// TestStackListHidesAStackADenyCovers: a deny on stacks.view written for one stack (by name, or as
// the stack resource) refuses that stack's own routes; the list must not show it either, while a
// deny for another environment hides nothing here.
func TestStackListHidesAStackADenyCovers(t *testing.T) {
	svc, r := newDenyListHarness(t)
	list := func() []string {
		code, raw := callAs(t, r, "ops", http.MethodGet, "/stacks?env=envAAA", "")
		if code != http.StatusOK {
			t.Fatalf("list: HTTP %d %s", code, raw)
		}
		return listedNames(t, raw)
	}
	if got := list(); !slices.Equal(got, []string{"api", "db", "web"}) {
		t.Fatalf("before any deny: %v", got)
	}
	for _, q := range []string{
		`INSERT INTO user_permissions (id, user_id, permission_key, effect, resource_type, resource_id, granted_by) VALUES ('d1', 'ops', 'stacks.view', 'deny', 'stack', 'web', 'admin')`,
		`INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, stack_name, granted_by) VALUES ('d2', 'ops', 'stacks.view', 'deny', 'envAAA', 'db', 'admin')`,
		`INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, stack_name, granted_by) VALUES ('d3', 'ops', 'stacks.view', 'deny', 'envOther', 'api', 'admin')`,
	} {
		if _, err := svc.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if got := list(); !slices.Equal(got, []string{"api"}) {
		t.Fatalf("with denies on web (resource) and db (stack name): %v, want [api]", got)
	}
}

// TestStackUpdateCheckLeavesOutDeniedAndUnreachableStacks: the update check takes names and reads an
// empty list as "every stack". A denied stack is dropped from "every stack", and a caller left with
// nothing they may see gets an empty answer rather than every stack's.
func TestStackUpdateCheckLeavesOutDeniedAndUnreachableStacks(t *testing.T) {
	svc, r := newDenyListHarness(t)
	h := &Handler{service: svc, app: &router.AppDeps{RBACService: rbac.NewService(svc.db)}}
	ctx := context.Background()

	if names, changed, err := h.namesWithoutDenied(ctx, "ops", "envAAA", nil); err != nil || changed || names != nil {
		t.Fatalf("no deny: %v changed=%v err=%v, want nil and unchanged", names, changed, err)
	}
	if _, err := svc.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, stack_name, granted_by) VALUES ('d1', 'ops', 'stacks.view', 'deny', 'envAAA', 'web', 'admin')`); err != nil {
		t.Fatal(err)
	}
	names, changed, err := h.namesWithoutDenied(ctx, "ops", "envAAA", nil)
	slices.Sort(names)
	if err != nil || !changed || !slices.Equal(names, []string{"api", "db"}) {
		t.Fatalf("deny on web, every stack asked: %v changed=%v err=%v, want [api db]", names, changed, err)
	}

	for _, tc := range []struct{ name, user, body string }{
		{"every name the caller asked for is denied", "ops", `{"stackNames":["web"]}`},
		{"a stack-scoped caller asks for a stack outside its grant", "one", `{"stackNames":["api"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, raw := callAs(t, r, tc.user, http.MethodPost, "/stacks/check-updates?env=envAAA", tc.body)
			if code != http.StatusOK {
				t.Fatalf("HTTP %d %s, want 200", code, raw)
			}
			var env struct {
				Data []StackUpdateResult `json:"data"`
			}
			if err := json.Unmarshal(raw, &env); err != nil || len(env.Data) != 0 {
				t.Fatalf("results %s (err %v), want none", raw, err)
			}
		})
	}
}
