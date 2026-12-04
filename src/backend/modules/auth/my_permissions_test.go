// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

func myPermissionsFixture(t *testing.T) (*Handler, func(role, perm, env string)) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, email, password_hash, created_at, updated_at) VALUES ('u1','u1','u1@example.test','x','now','now')`); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := &Handler{app: &router.AppDeps{DB: database, Logger: logger, RBACService: rbac.NewService(database)}, service: NewService(database, logger)}
	grant := func(role, perm, env string) {
		t.Helper()
		if _, err := database.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, role, role, `["`+perm+`"]`); err != nil {
			t.Fatal("roles", err)
		}
		var e any
		if env != "" {
			e = env
			if _, err := database.Exec(`INSERT INTO environments (id, name, connection_type, created_at, updated_at) VALUES (?, ?, 'agent', 'now', 'now')`, env, env); err != nil {
				t.Fatal("env", err)
			}
		}
		if _, err := database.Exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES (?, 'u1', ?, ?)`, "ur-"+role, role, e); err != nil {
			t.Fatal(err)
		}
	}
	return h, grant
}

func fetchMyPermissions(t *testing.T, h *Handler) MyPermissionsView {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me/permissions", nil)
	req = req.WithContext(context.WithValue(req.Context(), coreauth.UserContextKey, &coreauth.User{ID: "u1"}))
	rec := httptest.NewRecorder()
	h.HandleMyPermissions(rec, req)
	var env struct {
		Data MyPermissionsView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data
}

func TestMyPermissionsReportsWhatAnEnvironmentGrantAdds(t *testing.T) {
	h, grant := myPermissionsFixture(t)
	grant("r-env", "backups.manage", "envA")
	got := fetchMyPermissions(t, h)
	if len(got.Permissions) != 0 {
		t.Fatalf("an environment grant must not appear in the global set, got %v", got.Permissions)
	}
	if want := map[string][]string{"envA": {"backups.manage"}}; !reflect.DeepEqual(got.Environments, want) {
		t.Fatalf("environments = %v, want %v", got.Environments, want)
	}
}

func TestMyPermissionsLeavesGlobalGrantsOutOfTheEnvironmentMap(t *testing.T) {
	h, grant := myPermissionsFixture(t)
	grant("r-glob", "backups.manage", "")
	grant("r-env", "backups.view", "envA")
	got := fetchMyPermissions(t, h)
	if !reflect.DeepEqual(got.Permissions, []string{"backups.manage"}) {
		t.Fatalf("permissions = %v", got.Permissions)
	}
	if want := map[string][]string{"envA": {"backups.view"}}; !reflect.DeepEqual(got.Environments, want) {
		t.Fatalf("environments = %v, want %v", got.Environments, want)
	}
}
