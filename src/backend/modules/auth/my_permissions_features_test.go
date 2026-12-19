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
)

// TestMyPermissionsFeatures: the capability list is on every response, whoever asks, so a
// client can tell a McHarbor that decides on behalf of a user from one that does not.
func TestMyPermissionsFeatures(t *testing.T) {
	h, _ := myPermissionsFixture(t)
	if _, err := h.app.DB.Exec(`INSERT INTO users (id, username, email, password_hash, principal_kind, created_at, updated_at)
		VALUES ('svc1','svc1','svc1@example.test','x','service','now','now')`); err != nil {
		t.Fatal(err)
	}

	for _, userID := range []string{"u1", "svc1", "system"} {
		req := httptest.NewRequest(http.MethodGet, "/api/auth/me/permissions", nil)
		req = req.WithContext(context.WithValue(req.Context(), coreauth.UserContextKey, &coreauth.User{ID: userID}))
		rec := httptest.NewRecorder()
		h.HandleMyPermissions(rec, req)
		var raw struct {
			Data struct {
				Features []string `json:"features"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || !slices.Equal(raw.Data.Features, []string{"approvals.on_behalf"}) {
			t.Fatalf("%s: status %d features %v (body %s), want [approvals.on_behalf]", userID, rec.Code, raw.Data.Features, rec.Body.String())
		}
	}
}
