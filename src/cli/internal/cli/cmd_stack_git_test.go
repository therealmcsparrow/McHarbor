// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func pushServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/gitops/stacks/web/source": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"stackName": "web", "repoId": "r1", "branch": "main", "composePath": "deploy/compose.yml",
				"envPath": ".env", "writeback": "branch", "redeployOnPush": false, "watchPaths": []string{}})
		},
		"PUT /api/gitops/stacks/web/source": func(w http.ResponseWriter, body string) {
			var in map[string]any
			if err := json.Unmarshal([]byte(body), &in); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "bad body")
				return
			}
			ok(w, in)
		},
		"GET /api/gitops/repos/r1/push-deliveries": func(w http.ResponseWriter, _ string) {
			ok(w, []map[string]any{{
				"id": "d1", "branch": "main", "after": strings.Repeat("a", 40), "status": "accepted", "mode": "diff",
				"receivedAt": "2026-12-18T10:00:00Z",
				"results": []map[string]any{
					{"stackName": "web", "status": "failed", "message": "compose said no"},
					{"stackName": "db", "status": "succeeded"},
				},
			}})
		},
	})
}

func putBody(t *testing.T, f *fakeServer) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/gitops/stacks/web/source"]), &got); err != nil {
		t.Fatalf("no PUT body: %v", err)
	}
	return got
}

func TestStackGitSwitchesPushRedeployAndKeepsTheLink(t *testing.T) {
	f := pushServer(t)
	code, _, stderr := run(t, f, goodKey, "--yes", "stack", "git", "web", "--redeploy-on-push=true", "--watch", "shared/**", "--watch", "*.conf")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got := putBody(t, f)
	if got["redeployOnPush"] != true || got["repoId"] != "r1" || got["composePath"] != "deploy/compose.yml" || got["envPath"] != ".env" || got["writeback"] != "branch" {
		t.Fatalf("PUT = %v, want the link kept and the toggle on", got)
	}
	if w, _ := got["watchPaths"].([]any); len(w) != 2 || w[0] != "shared/**" {
		t.Fatalf("watchPaths = %v", got["watchPaths"])
	}
}

func TestStackGitSwitchesOffAndClears(t *testing.T) {
	f := pushServer(t)
	if code, _, stderr := run(t, f, goodKey, "stack", "git", "web", "--redeploy-on-push=false", "--clear-watch"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got := putBody(t, f)
	if got["redeployOnPush"] != false {
		t.Fatalf("PUT = %v, want redeployOnPush false", got)
	}
	if w, ok := got["watchPaths"].([]any); !ok || len(w) != 0 {
		t.Fatalf("watchPaths = %v, want an empty list", got["watchPaths"])
	}
}

func TestStackGitRefusesBadInputWithoutARequest(t *testing.T) {
	f := pushServer(t)
	for _, args := range [][]string{
		{"stack", "git", "web"},
		{"stack", "git", "web", "--redeploy-on-push=maybe"},
		{"stack", "git", "web", "--watch", "a", "--clear-watch"},
	} {
		if code, _, _ := run(t, f, goodKey, args...); code != ExitUsage {
			t.Errorf("%v exit %d, want %d", args, code, ExitUsage)
		}
	}
	if len(f.requests) != 0 {
		t.Fatalf("a refused command made %d requests", len(f.requests))
	}
}

func allowServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"PUT /api/gitops/stacks/web/allowed-secrets": func(w http.ResponseWriter, body string) {
			var in map[string]any
			if err := json.Unmarshal([]byte(body), &in); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "bad body")
				return
			}
			ok(w, map[string]any{"stackName": "web", "allowedSecrets": in["secrets"]})
		},
	})
}

func TestStackGitSetsTheAllowedVaultSecrets(t *testing.T) {
	f := allowServer(t)
	code, _, stderr := run(t, f, goodKey, "--yes", "stack", "git", "web", "--allow-secret", "DB_PASSWORD", "--allow-secret", "API_KEY")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/gitops/stacks/web/allowed-secrets"]), &got); err != nil {
		t.Fatalf("no PUT body: %v", err)
	}
	if s, _ := got["secrets"].([]any); len(s) != 2 || s[0] != "DB_PASSWORD" || s[1] != "API_KEY" {
		t.Fatalf("secrets = %v", got["secrets"])
	}
	if _, touched := f.bodies["PUT /api/gitops/stacks/web/source"]; touched {
		t.Fatal("setting only the allow-list rewrote the Git source")
	}

	f = allowServer(t)
	if code, _, stderr := run(t, f, goodKey, "--yes", "stack", "git", "web", "--clear-allowed-secrets"); code != ExitOK {
		t.Fatalf("clear: exit %d: %s", code, stderr)
	}
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/gitops/stacks/web/allowed-secrets"]), &got); err != nil {
		t.Fatalf("no PUT body: %v", err)
	}
	if s, ok := got["secrets"].([]any); !ok || len(s) != 0 {
		t.Fatalf("secrets = %v, want an empty list", got["secrets"])
	}
	if code, _, _ := run(t, f, goodKey, "stack", "git", "web", "--allow-secret", "A", "--clear-allowed-secrets"); code != ExitUsage {
		t.Fatalf("--allow-secret with --clear-allowed-secrets exit %d, want %d", code, ExitUsage)
	}
}

func TestGitopsPushDeliveriesShowsOutcomesAndFailures(t *testing.T) {
	f := pushServer(t)
	code, out, stderr := run(t, f, goodKey, "gitops", "push-deliveries", "r1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"aaaaaaaa", "accepted", "diff", "web=failed, db=succeeded", "web: compose said no"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}
