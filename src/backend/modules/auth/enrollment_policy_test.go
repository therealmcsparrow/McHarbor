// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type fakeEnrollment struct{ owed bool }

func (f fakeEnrollment) EnrollmentOwed(context.Context, *coreauth.User) (bool, error) {
	return f.owed, nil
}

func sessionBody(t *testing.T, enrollment MFAEnrollment) string {
	t.Helper()
	app := &router.AppDeps{Config: &config.Config{}, Logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))}
	h := NewHandlerWithMFA(app, nil, enrollment)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	req = req.WithContext(context.WithValue(req.Context(), coreauth.UserContextKey, &coreauth.User{ID: "u1", Username: "dana"}))
	rec := httptest.NewRecorder()
	h.HandleSession(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// TestSessionReadsTheInjectedEnrollmentPolicy checks the session flag comes from the
// policy main.go injects (it used to come from an AppDeps field), and that no policy means
// nobody is held, as on a host without the mfa module.
func TestSessionReadsTheInjectedEnrollmentPolicy(t *testing.T) {
	if body := sessionBody(t, fakeEnrollment{owed: true}); !strings.Contains(body, `"mfaEnrollmentRequired":true`) {
		t.Fatalf("owed policy: body %s lacks the flag", body)
	}
	if body := sessionBody(t, nil); strings.Contains(body, "mfaEnrollmentRequired") {
		t.Fatalf("no policy: body %s carries the flag", body)
	}
}
