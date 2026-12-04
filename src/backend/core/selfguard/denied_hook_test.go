// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package selfguard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestRefuseRunsTheServiceDeniedHook checks a refusal reaches the denial hook of the RBAC
// service the middleware was built with, now that the hook is no longer a package global.
func TestRefuseRunsTheServiceDeniedHook(t *testing.T) {
	var denied []rbac.Permission
	svc := rbac.NewService(nil, rbac.WithDeniedHooks(func(_ *http.Request, _ *auth.User, perm rbac.Permission, _ string) {
		denied = append(denied, perm)
	}, nil))
	h := Middleware(svc, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Refuse(w, r, nil, &Refusal{Target: "stack"}, audit.Entry{})
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/stacks/x/up", nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "dana"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
	if len(denied) != 1 || denied[0] != Permission {
		t.Fatalf("denied hook saw %v, want [%s]", denied, Permission)
	}
}
