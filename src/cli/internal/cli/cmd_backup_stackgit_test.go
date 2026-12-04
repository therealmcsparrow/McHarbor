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

func TestBackupStackGitRestoreAppliesTheReviewedPlan(t *testing.T) {
	var mu sync.Mutex
	var applies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case "/api/gitops/stack-backups/p1/restore/plan":
			ok(w, map[string]any{"commit": "abcdef0123456789abcdef0123456789abcdef01", "plan": map[string]any{
				"fingerprint": "fp-9", "steps": []any{}, "summary": map[string]int{"create": 1, "change": 0, "delete": 0},
			}})
		case "/api/gitops/stack-backups/p1/restore/apply":
			var body map[string]any
			if err := json.Unmarshal(valueOr(io.ReadAll(r.Body)), &body); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "bad body")
				return
			}
			mu.Lock()
			applies = append(applies, body)
			mu.Unlock()
			ok(w, map[string]any{"applied": 1})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	fs := &fakeServer{Server: srv}

	if code, _, _ := run(t, fs, goodKey, "backup", "stack-git", "restore", "p1", "--commit", "+main"); code != ExitUsage {
		t.Fatalf("a bad commit must be a usage error, got %d", code)
	}
	if code, _, stderr := run(t, fs, goodKey, "backup", "stack-git", "restore", "p1", "--commit", "abcdef0", "--plan-only"); code != ExitOK {
		t.Fatalf("plan-only: exit %d: %s", code, stderr)
	}
	mu.Lock()
	if len(applies) != 0 {
		t.Fatalf("--plan-only reached apply: %v", applies)
	}
	mu.Unlock()
	if code, _, stderr := run(t, fs, goodKey, "backup", "stack-git", "restore", "p1", "--commit", "abcdef0", "--confirm", "p1"); code != ExitOK {
		t.Fatalf("restore: exit %d: %s", code, stderr)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(applies) != 1 || applies[0]["fingerprint"] != "fp-9" || applies[0]["commit"] != "abcdef0123456789abcdef0123456789abcdef01" {
		t.Fatalf("applies = %v, want the reviewed fingerprint and the full sha", applies)
	}
}

// TestBackupStackGitRunsListsTheRunHistory: `runs` reads the plan's runs route and prints each
// run's trigger, status and error.
func TestBackupStackGitRunsListsTheRunHistory(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case "/api/gitops/stack-backups/p1/runs":
			ok(w, []map[string]any{
				{"id": "r2", "trigger": "scheduled", "status": "failed", "stacks": 3, "error": "remote moved", "startedAt": "2026-12-03T03:00:00Z"},
				{"id": "r1", "trigger": "manual", "status": "success", "commit": "abcdef01", "stacks": 3, "startedAt": "2026-12-02T03:00:00Z"},
			})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	code, stdout, stderr := run(t, &fakeServer{Server: srv}, goodKey, "backup", "stack-git", "runs", "p1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"r2", "scheduled", "failed", "remote moved", "r1", "manual", "abcdef01"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("output lacks %q:\n%s", want, stdout)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	seen := false
	for _, p := range paths {
		seen = seen || p == "/api/gitops/stack-backups/p1/runs"
	}
	if !seen {
		t.Fatalf("the runs route was not called: %v", paths)
	}
}

// TestBackupStackGitListShowsTheEnvironmentAndSendsTheContextEnvironment: an
// environment-scoped plan is listed with its environment id, and the context environment
// travels as ?env= so an environment-scoped grant passes the route gate.
func TestBackupStackGitListShowsTheEnvironmentAndSendsTheContextEnvironment(t *testing.T) {
	var mu sync.Mutex
	var gotEnv string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case "/api/gitops/stack-backups":
			mu.Lock()
			gotEnv = r.URL.Query().Get("env")
			mu.Unlock()
			ok(w, []map[string]any{{"id": "p1", "name": "prod stacks", "environmentId": "env-prod"}})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	code, stdout, stderr := run(t, &fakeServer{Server: srv}, goodKey, "--env", "env-prod", "backup", "stack-git", "list")
	if code != ExitOK || !strings.Contains(stdout, "env-prod") || !strings.Contains(stdout, "ENVIRONMENT") {
		t.Fatalf("exit %d: %q %s", code, stdout, stderr)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotEnv != "env-prod" {
		t.Fatalf("the list was asked for env %q, want env-prod", gotEnv)
	}
}
