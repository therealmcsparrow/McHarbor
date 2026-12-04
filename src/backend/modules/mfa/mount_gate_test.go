// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package mfa

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestMountContributesTheEnrollmentGateAfterTheSession checks Mount puts the enrolment
// gate right after the session on host and plugin routes alike, and that the gate it
// contributes holds a covered user who has not enrolled.
func TestMountContributesTheEnrollmentGateAfterTheSession(t *testing.T) {
	database := newPolicyDB(t, "all")
	if _, err := database.Exec(`CREATE TABLE user_mfa (user_id TEXT PRIMARY KEY, enabled INTEGER NOT NULL DEFAULT 0)`); err != nil {
		t.Fatalf("create user_mfa: %v", err)
	}
	app := router.NewAppDeps(&config.Config{}, database, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	Mount(app)

	gates := app.ProtectedGates()
	if len(gates) != 1 {
		t.Fatalf("gates = %d, want 1", len(gates))
	}
	g := gates[0]
	if g.Name != "mfa-enrollment" || g.Phase != router.PhaseAfterSession || g.HostRoutesOnly {
		t.Fatalf("gate = %s/%s hostOnly=%v, want mfa-enrollment/after-session on every route", g.Name, g.Phase, g.HostRoutesOnly)
	}

	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodGet, "/api/containers", nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "dana"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("covered, unenrolled user: status %d, want 403", rec.Code)
	}
}
