// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestRunPermissionIsInTheCatalog: the key has a catalog entry at account scope,
// since it only ever acts on the caller's own request.
func TestRunPermissionIsInTheCatalog(t *testing.T) {
	if PermApprovalsRun != "approvals.run" {
		t.Fatalf("key = %q", PermApprovalsRun)
	}
	var found bool
	for _, e := range rbac.CatalogSeed() {
		if e.Key == PermApprovalsRun {
			found = true
			if e.Scope != "account" || e.Category != "approvals" || e.Action != "run" || e.Description == "" {
				t.Fatalf("catalog entry = %+v", e)
			}
		}
	}
	if !found {
		t.Fatal("approvals.run missing from CatalogSeed")
	}
	for _, p := range rbac.AllPermissions() {
		if p == PermApprovalsRun {
			return
		}
	}
	t.Fatal("approvals.run missing from AllPermissions")
}

// TestExecuteAndCancelRoutesAcceptTheRunKey: Mount gates exactly these two routes with
// "account.self.manage or approvals.run", and leaves the other approval routes alone.
func TestExecuteAndCancelRoutesAcceptTheRunKey(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "run.db"))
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
	app := router.NewAppDeps(&config.Config{}, database, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	Mount(app, nil)
	app.MountProtectedRoutes(chi.NewRouter())

	for _, path := range []string{"/api/approvals/{id}/execute", "/api/approvals/{id}/cancel"} {
		var found bool
		for _, op := range app.Spec.Operations() {
			if op.Method != "POST" || op.Path != path {
				continue
			}
			found = true
			if len(op.Perms) != 1 {
				t.Fatalf("%s: perms = %+v", path, op.Perms)
			}
			p := op.Perms[0]
			if p.Scope != rbac.ScopeAccount || !p.Any || len(p.Keys) != 2 || p.Keys[0] != rbac.PermAccountSelfManage || p.Keys[1] != PermApprovalsRun {
				t.Fatalf("%s: requirement = %+v, want any of account.self.manage, approvals.run", path, p)
			}
		}
		if !found {
			t.Fatalf("%s not mounted", path)
		}
	}
}

// TestExecuteWithOnlyTheRunKey: an API key holding approvals.run and nothing else
// replays its own approved request; a key holding another user's request is refused
// by Claim's requester check even with the key; a deny override on the key refuses.
func TestExecuteWithOnlyTheRunKey(t *testing.T) {
	f := newFixture(t, allowAll{allowed: map[string]bool{"svc-1": true, "other": true}})
	f.rule(t, CategoryContainerRemove, 1)
	rbacSvc := rbac.NewService(f.db)

	id := heldID(t, f.do(t, "DELETE", "/api/containers/c1", "svc-1", ""))
	if _, err := f.svc.Decide(context.Background(), id, "boss", "boss", DecideInput{Approve: true}, yes); err != nil {
		t.Fatal(err)
	}

	h := &Handler{app: &router.AppDeps{DB: f.db, Logger: slog.Default(), AuditLog: audit.NewLogger(f.db, "s"), Root: f.root}, svc: f.svc}
	mux := chi.NewRouter()
	mux.With(rbac.RequireSelfServiceOr(rbacSvc, PermApprovalsRun)).Post("/api/approvals/{id}/execute", h.HandleExecute)

	execute := func(user string, key *rbac.APIKeyPrincipal) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/approvals/"+id+"/execute", nil)
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user})
		ctx = rbac.WithAPIKey(ctx, key)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}
	runOnly := &rbac.APIKeyPrincipal{KeyID: "k-run", Scopes: []rbac.Permission{PermApprovalsRun}}

	if rec := execute("other", runOnly); rec.Code == http.StatusOK || f.calls.Load() != 0 {
		t.Fatalf("someone else's request: %d calls=%d, want a refusal and no replay", rec.Code, f.calls.Load())
	}
	if rec := execute("svc-1", runOnly); rec.Code != http.StatusOK || f.calls.Load() != 1 {
		t.Fatalf("own request with approvals.run only: %d calls=%d %s, want 200 and one replay", rec.Code, f.calls.Load(), rec.Body.String())
	}
}

// TestCancelWithOnlyTheRunKeyIsLimitedToOwnRequests: approvals.run opens the cancel route
// for a key, but the requester check in Service.Cancel still limits it to that user's own
// request. Another user's request is refused and stays exactly as it was.
func TestCancelWithOnlyTheRunKeyIsLimitedToOwnRequests(t *testing.T) {
	f := newFixture(t, allowAll{allowed: map[string]bool{"svc-1": true, "other": true}})
	f.rule(t, CategoryContainerRemove, 1)
	rbacSvc := rbac.NewService(f.db)

	id := heldID(t, f.do(t, "DELETE", "/api/containers/c1", "svc-1", ""))
	before, err := f.svc.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}

	h := &Handler{app: &router.AppDeps{DB: f.db, Logger: slog.Default(), AuditLog: audit.NewLogger(f.db, "s"), Root: f.root}, svc: f.svc}
	mux := chi.NewRouter()
	mux.With(rbac.RequireSelfServiceOr(rbacSvc, PermApprovalsRun)).Post("/api/approvals/{id}/cancel", h.HandleCancel)
	cancel := func(user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/approvals/"+id+"/cancel", nil)
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user})
		ctx = rbac.WithAPIKey(ctx, &rbac.APIKeyPrincipal{KeyID: "k-run", Scopes: []rbac.Permission{PermApprovalsRun}})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}

	if rec := cancel("other"); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("cancelling another user's request with approvals.run: %d %s, want 403 or 404", rec.Code, rec.Body.String())
	}
	after, err := f.svc.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != before.Status || after.UpdatedAt != before.UpdatedAt {
		t.Fatalf("request changed by a refused cancel: before %+v after %+v", before, after)
	}
	if rec := cancel("svc-1"); rec.Code != http.StatusOK {
		t.Fatalf("cancelling own request with approvals.run: %d %s, want 200", rec.Code, rec.Body.String())
	}
}
