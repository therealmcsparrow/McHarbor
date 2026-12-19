// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
)

// TestMyPermissionsKind: a service principal reads "service", everyone else "user",
// so a client can tell whether the key it holds belongs to an unattended account.
func TestMyPermissionsKind(t *testing.T) {
	h, _ := myPermissionsFixture(t)
	if _, err := h.app.DB.Exec(`INSERT INTO users (id, username, email, password_hash, principal_kind, created_at, updated_at)
		VALUES ('svc1','svc1','svc1@example.test','x','service','now','now')`); err != nil {
		t.Fatal(err)
	}

	kindOf := func(userID string) (string, bool) {
		req := httptest.NewRequest(http.MethodGet, "/api/auth/me/permissions", nil)
		req = req.WithContext(context.WithValue(req.Context(), coreauth.UserContextKey, &coreauth.User{ID: userID}))
		rec := httptest.NewRecorder()
		h.HandleMyPermissions(rec, req)
		var raw struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		kind, present := raw.Data["kind"].(string)
		return kind, present
	}

	if kind, ok := kindOf("svc1"); !ok || kind != "service" {
		t.Fatalf("service principal: kind = %q (present=%v), want service", kind, ok)
	}
	if kind, ok := kindOf("u1"); !ok || kind != "user" {
		t.Fatalf("ordinary user: kind = %q (present=%v), want user", kind, ok)
	}
}
