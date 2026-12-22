// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestPageLoadsDoNotUseUpTheLoginBudget: the status is read on every page load, so reading it must not
// refuse a sign-in, while the sign-in itself stays limited to ten a minute.
func TestPageLoadsDoNotUseUpTheLoginBudget(t *testing.T) {
	ext, _, database := newExternalLoginFixture(t, false, 1000)
	app := ext.h.app
	app.DB = database
	Mount(app)
	h := router.New(app)
	status := func(method, path string) int {
		req := httptest.NewRequest(method, path, http.NoBody)
		req.RemoteAddr = "192.0.2.7:4000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 40 {
		for _, path := range []string{"/api/auth/status", "/api/auth/password-policy"} {
			if code := status(http.MethodGet, path); code != http.StatusOK {
				t.Fatalf("GET %s number %d = %d", path, i+1, code)
			}
		}
	}
	for i := range 10 {
		if code := status(http.MethodPost, "/api/auth/login"); code == http.StatusTooManyRequests {
			t.Fatalf("sign-in %d was refused after page loads", i+1)
		}
	}
	if code := status(http.MethodPost, "/api/auth/login"); code != http.StatusTooManyRequests {
		t.Fatalf("the eleventh sign-in in a minute = %d, want 429", code)
	}
}
