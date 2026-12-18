// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// routeServer answers the two routes the preview-routing commands reach and keeps the body of the save.
func routeServer(t *testing.T) (*fakeServer, func() map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var saved map[string]any
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+goodKey {
			fail(w, http.StatusUnauthorized, "err.auth.required", "Authentication required")
			return
		}
		switch {
		case r.URL.Path == "/api/gitops/hostname-providers" && r.Method == http.MethodGet:
			ok(w, []map[string]any{{"plugin": "proxy-a"}, {"plugin": "proxy-b"}})
		case r.URL.Path == "/api/gitops/pipelines/pipe1" && r.Method == http.MethodPut:
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("reading the body: %v", err)
			}
			mu.Lock()
			if err := json.Unmarshal(raw, &saved); err != nil {
				t.Errorf("decoding the body: %v", err)
			}
			mu.Unlock()
			ok(w, map[string]any{"id": "pipe1"})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, func() map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return saved
	}
}

func TestPreviewProvidersListsTheDeclaredProviders(t *testing.T) {
	f, _ := routeServer(t)
	code, stdout, stderr := run(t, f, goodKey, "gitops", "preview", "providers")
	if code != 0 || !strings.Contains(stdout, "proxy-a") || !strings.Contains(stdout, "proxy-b") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestPreviewRouteSendsOnlyTheFlagsGiven(t *testing.T) {
	f, saved := routeServer(t)
	code, _, stderr := run(t, f, goodKey, "gitops", "preview", "route", "pipe1",
		"--provider", "proxy-b", "--environment", "e1", "--target", "{stack}-web-1", "--port", "8080")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	policy, _ := saved()["preview"].(map[string]any)
	if policy["routeProvider"] != "proxy-b" || policy["routeEnvironmentId"] != "e1" || policy["routeTarget"] != "{stack}-web-1" || policy["routePort"] != float64(8080) {
		t.Fatalf("saved = %+v", saved())
	}

	if code, _, stderr := run(t, f, goodKey, "gitops", "preview", "route", "pipe1", "--port", "9090"); code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	policy, _ = saved()["preview"].(map[string]any)
	if _, sent := policy["routeProvider"]; sent || policy["routePort"] != float64(9090) {
		t.Fatalf("a flag that was not given was sent: %+v", policy)
	}
}

func TestPreviewRouteOffClearsTheProviderAndNeedsAFlag(t *testing.T) {
	f, saved := routeServer(t)
	if code, _, stderr := run(t, f, goodKey, "gitops", "preview", "route", "pipe1", "--off"); code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	policy, _ := saved()["preview"].(map[string]any)
	if provider, sent := policy["routeProvider"]; !sent || provider != "" {
		t.Fatalf("--off did not clear the provider: %+v", policy)
	}
	if code, _, _ := run(t, f, goodKey, "gitops", "preview", "route", "pipe1"); code != ExitUsage {
		t.Fatalf("a route command with nothing to change exited %d, want the usage code", code)
	}
	if code, _, _ := run(t, f, goodKey, "gitops", "preview", "route", "pipe1", "--off", "--provider", "proxy-a"); code != ExitUsage {
		t.Fatalf("--off with --provider exited %d, want the usage code", code)
	}
}
