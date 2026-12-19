// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestServicePrincipalExecuteApproval records what McHarbor does today when a service
// principal's API key calls POST /approvals/{id}/execute behind RequireSelfService:
// the route checks only that the key carries account.self.manage and never reads the
// principal kind, so the key replays its own approved request, and the same key
// without that scope is refused. Claim still limits execution to the requester.
func TestServicePrincipalExecuteApproval(t *testing.T) {
	f := newFixture(t, allowAll{allowed: map[string]bool{"svc-1": true}})
	f.rule(t, CategoryContainerRemove, 1)
	if _, err := f.db.Exec(`INSERT INTO users (id, username, password_hash, principal_kind) VALUES ('svc-1', 'svc-1', 'x', 'service')`); err != nil {
		t.Fatal(err)
	}
	rbacSvc := rbac.NewService(f.db)
	if service, err := rbacSvc.IsServicePrincipal(context.Background(), "svc-1"); err != nil || !service {
		t.Fatalf("fixture principal is not a service principal: %v %v", service, err)
	}

	id := heldID(t, f.do(t, "DELETE", "/api/containers/c1", "svc-1", ""))
	if _, err := f.svc.Decide(context.Background(), id, "boss", "boss", DecideInput{Approve: true}, yes); err != nil {
		t.Fatal(err)
	}

	h := &Handler{app: &router.AppDeps{DB: f.db, Logger: slog.Default(), AuditLog: audit.NewLogger(f.db, "s"), Root: f.root}, svc: f.svc}
	mux := chi.NewRouter()
	mux.With(rbac.RequireSelfService(rbacSvc)).Post("/api/approvals/{id}/execute", h.HandleExecute)

	execute := func(key *rbac.APIKeyPrincipal) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/approvals/"+id+"/execute", nil)
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "svc-1", Username: "svc-1"})
		ctx = rbac.WithAPIKey(ctx, key)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}

	narrow := &rbac.APIKeyPrincipal{KeyID: "k-narrow", Scopes: []rbac.Permission{rbac.PermContainersView}}
	if rec := execute(narrow); rec.Code != http.StatusForbidden || f.calls.Load() != 0 {
		t.Fatalf("service key without account.self.manage: %d calls=%d, want 403 and no replay", rec.Code, f.calls.Load())
	}
	self := &rbac.APIKeyPrincipal{KeyID: "k-self", Scopes: []rbac.Permission{rbac.PermAccountSelfManage}}
	if rec := execute(self); rec.Code != http.StatusOK || f.calls.Load() != 1 {
		t.Fatalf("service key with account.self.manage: %d calls=%d %s, want 200 and one replay", rec.Code, f.calls.Load(), rec.Body.String())
	}
}
