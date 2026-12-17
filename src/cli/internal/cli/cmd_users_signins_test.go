// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestUserSignInsListsTheHistory(t *testing.T) {
	f := groupServer(t, map[string]func(w http.ResponseWriter, body string){
		"GET /api/users/u2/sign-ins": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []any{
				map[string]any{"id": "a1", "createdAt": "2026-12-17T10:00:00Z", "ipAddress": "198.51.100.20", "browser": "Firefox", "succeeded": true},
				map[string]any{"id": "a2", "createdAt": "2026-12-17T09:00:00Z", "ipAddress": "203.0.113.7", "browser": "curl", "succeeded": false, "reason": "invalid_credentials"},
			}, "total": 2, "page": 1, "perPage": 100, "totalPages": 1})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "user", "sign-ins", "u2", "--limit", "100")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"198.51.100.20", "Firefox", "203.0.113.7", "invalid_credentials", "2026-12-17T10:00:00Z"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	last := f.requests[len(f.requests)-1]
	if got := last.URL.Query().Get("per_page"); got != "100" {
		t.Errorf("per_page = %q; want the --limit value", got)
	}
}

func TestUserSignInsNamesTheMissingPermission(t *testing.T) {
	f := groupServer(t, nil)
	code, _, stderr := run(t, f, goodKey, "user", "sign-ins", "u2")
	if code != ExitForbidden || !strings.Contains(stderr, "missing permission: sessions.view") {
		t.Fatalf("exit %d, stderr %q; want 4 naming sessions.view", code, stderr)
	}
}
