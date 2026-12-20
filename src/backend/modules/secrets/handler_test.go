// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// TestDeleteLinkedReturns409WithUsers proves a linked secret cannot be deleted,
// even forced, and that the refusal names the field that still uses it.
func TestDeleteLinkedReturns409WithUsers(t *testing.T) {
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "handler.db"))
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
		"INSERT INTO registries (id, name, url, password) VALUES ('reg1', 'ghcr', 'https://reg.test', '')",
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seeding %q: %v", stmt, err)
		}
	}

	svc := coresecrets.NewService(database, enc, allowAll{})
	ctx := t.Context()
	sec, _, err := svc.Create(ctx, "user1", "", coresecrets.CreateRequest{
		Name: "REGISTRY_GHCR", Scope: coresecrets.ScopeGlobal, Value: "pw",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	target := coresecrets.LinkTarget{Table: "registries", RowID: "reg1", Field: "password", RowName: "ghcr"}
	if err := svc.Link(ctx, "user1", target, sec.ID); err != nil {
		t.Fatalf("link: %v", err)
	}

	h := &Handler{app: &router.AppDeps{}, service: svc}
	mux := chi.NewRouter()
	mux.Delete("/{id}", h.HandleDelete)

	req := httptest.NewRequest(http.MethodDelete, "/"+sec.ID+"?force=true", nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user1"}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body %s", rec.Code, rec.Body)
	}
	var body struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
		Data    struct {
			UsedBy []struct {
				ResourceType string  `json:"resourceType"`
				ResourceName *string `json:"resourceName"`
				Field        *string `json:"field"`
			} `json:"usedBy"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.Code != string(ErrSecretLinkedInUse) {
		t.Errorf("code = %q, want %q", body.Code, ErrSecretLinkedInUse)
	}
	if len(body.Data.UsedBy) != 1 {
		t.Fatalf("usedBy has %d entries, want 1", len(body.Data.UsedBy))
	}
	use := body.Data.UsedBy[0]
	if use.ResourceType != "link:registries" || use.ResourceName == nil || *use.ResourceName != "ghcr" ||
		use.Field == nil || *use.Field != "password" {
		t.Errorf("usedBy[0] = %+v", use)
	}
	if _, err := svc.ByID(ctx, sec.ID); err != nil {
		t.Errorf("secret deleted despite the 409: %v", err)
	}
}

// TestPatchScopeOfLinkedReturns409WithUsers proves a linked secret keeps its scope, and the
// refusal names the field that links it so the operator knows where to unlink.
func TestPatchScopeOfLinkedReturns409WithUsers(t *testing.T) {
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "handler.db"))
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
		"INSERT INTO environments (id, name) VALUES ('env1', 'prod')",
		"INSERT INTO registries (id, name, url, password) VALUES ('reg1', 'ghcr', 'https://reg.test', '')",
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seeding %q: %v", stmt, err)
		}
	}
	svc := coresecrets.NewService(database, enc, allowAll{})
	ctx := t.Context()
	sec, _, err := svc.Create(ctx, "user1", "", coresecrets.CreateRequest{
		Name: "REGISTRY_GHCR", Scope: coresecrets.ScopeGlobal, Value: "pw",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	target := coresecrets.LinkTarget{Table: "registries", RowID: "reg1", Field: "password", RowName: "ghcr"}
	if err := svc.Link(ctx, "user1", target, sec.ID); err != nil {
		t.Fatalf("link: %v", err)
	}

	h := &Handler{app: &router.AppDeps{}, service: svc}
	mux := chi.NewRouter()
	mux.Patch("/{id}", h.HandlePatch)
	req := httptest.NewRequest(http.MethodPatch, "/"+sec.ID+"?env=env1",
		strings.NewReader(`{"scope":"environment","environmentId":"env1"}`))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user1"}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body %s", rec.Code, rec.Body)
	}
	var body struct {
		Code string `json:"code"`
		Data struct {
			UsedBy []struct {
				ResourceType string `json:"resourceType"`
			} `json:"usedBy"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.Code != string(ErrSecretLinkedScope) || len(body.Data.UsedBy) != 1 || body.Data.UsedBy[0].ResourceType != "link:registries" {
		t.Fatalf("body = %+v, want %s naming the registry", body, ErrSecretLinkedScope)
	}
	if got, err := svc.ByID(ctx, sec.ID); err != nil || got.Scope != coresecrets.ScopeGlobal {
		t.Fatalf("scope after the 409 = %v (%v)", got, err)
	}
}
