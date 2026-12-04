// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package system

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func modulesGateDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "m.db")+"?_pragma=foreign_keys(1)")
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
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('viewer', 'viewer', 'x'), ('nobody', 'nobody', 'x')`,
		`INSERT INTO roles (id, name, description, permissions, created_at, updated_at) VALUES ('r_sys', 'System viewer', '', '["system.view"]', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		`INSERT INTO user_roles (id, user_id, role_id, created_at, updated_at) VALUES ('ur', 'viewer', 'r_sys', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %s: %v", q, err)
		}
	}
	return database
}

// modulesRoute mounts GET /system/modules through the same mountModulesRoute Mount calls, so
// the gate under test is the one routes.go ships.
func modulesRoute(database *sql.DB, describe func() ([]module.Info, []string, error)) http.Handler {
	app := &router.AppDeps{DB: database, RBACService: rbac.NewService(database), Logger: slog.New(slog.DiscardHandler)}
	h := &Handler{app: app, modules: describe}
	mux := chi.NewRouter()
	root := apispec.NewRouter(mux, apispec.NewRegistry(), "/api", apispec.GroupProtected)
	root.Route("/system", func(r *apispec.Router) { mountModulesRoute(r, app, h) })
	return mux
}

func getModules(t *testing.T, route http.Handler, user string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/system/modules", nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	route.ServeHTTP(rec, req)
	return rec
}

// TestModulesListIsGatedBySystemView: discovery hides wiring in init(), so the list of
// linked modules is an operator read behind system.view; without the key it is refused.
func TestModulesListIsGatedBySystemView(t *testing.T) {
	database := modulesGateDB(t)
	called := false
	route := modulesRoute(database, func() ([]module.Info, []string, error) {
		called = true
		return []module.Info{{Name: "a", Provides: []string{"k"}, Requires: []string{}, Optional: []string{}}}, []string{"app"}, nil
	})

	if rec := getModules(t, route, "nobody"); rec.Code != http.StatusForbidden {
		t.Fatalf("without system.view: status %d, want 403", rec.Code)
	}
	if called {
		t.Fatal("the module host was described for a caller without system.view")
	}

	rec := getModules(t, route, "viewer")
	if rec.Code != http.StatusOK {
		t.Fatalf("with system.view: status %d, want 200: %s", rec.Code, rec.Body)
	}
	var body struct {
		Data ModuleList `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data.Modules) != 1 || body.Data.Modules[0].Name != "a" || len(body.Data.Supplied) != 1 {
		t.Fatalf("body = %+v", body.Data)
	}
}

// TestModulesListReportsAPlanFailure: a host that cannot plan answers 500 with the
// internal-error code, never a partial list.
func TestModulesListReportsAPlanFailure(t *testing.T) {
	database := modulesGateDB(t)
	route := modulesRoute(database, func() ([]module.Info, []string, error) {
		return nil, nil, &module.MissingProviderError{Module: "x", Key: "y"}
	})
	rec := getModules(t, route, "viewer")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	var body struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Success || body.Code != "err.internal_server" {
		t.Fatalf("body = %s", rec.Body)
	}
}
