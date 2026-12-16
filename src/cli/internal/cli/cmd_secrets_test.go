// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func secretsServer(t *testing.T, secrets []map[string]any) (*fakeServer, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch strings.TrimSuffix(r.URL.Path, "/") {
		case "/api/secrets":
			ok(w, map[string]any{"items": secrets, "total": len(secrets)})
		case "/api/secrets/sec1/references":
			ok(w, []map[string]any{
				{"id": "r1", "resourceType": "link:git_repos", "resourceName": "infra", "field": "apiToken", "environmentId": "env1"},
				{"id": "r2", "resourceType": "link:ai_provider_connections", "resourceName": "openai", "field": "apiKey"},
				{"id": "r3", "resourceType": "stack", "resourceName": "web", "field": "DB_PASSWORD", "environmentId": "env1"},
			})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen
}

// TestSecretsUsedByResolvesNameThenListsReferences: the name becomes an id through the list
// route and the references table shows readable store names for links.
func TestSecretsUsedByResolvesNameThenListsReferences(t *testing.T) {
	f, seen := secretsServer(t, []map[string]any{
		{"id": "sec1", "name": "DB_PASSWORD", "scope": "global"},
		{"id": "sec9", "name": "DB_PASSWORD_OLD", "scope": "global"},
	})
	code, stdout, stderr := run(t, f, goodKey, "secrets", "used-by", "db_password")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	for _, want := range []string{"STORE", "git repo", "infra", "apiToken", "AI provider", "openai", "stack", "web"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "link:") {
		t.Errorf("stdout still shows a raw link type:\n%s", stdout)
	}
	joined := strings.Join(*seen, "\n")
	if !strings.Contains(joined, "search=DB_PASSWORD") || !strings.Contains(joined, "/api/secrets/sec1/references") {
		t.Errorf("requests %v; want a name search and the references of sec1", *seen)
	}
}

// TestSecretsUsedByAmbiguousNameListsCandidates: the same name in two scopes is never guessed.
func TestSecretsUsedByAmbiguousNameListsCandidates(t *testing.T) {
	f, seen := secretsServer(t, []map[string]any{
		{"id": "sec1", "name": "TOKEN", "scope": "global"},
		{"id": "sec2", "name": "TOKEN", "scope": "environment", "environmentName": "prod"},
	})
	code, _, stderr := run(t, f, goodKey, "secrets", "used-by", "TOKEN")
	if code == 0 || !strings.Contains(stderr, "sec1") || !strings.Contains(stderr, "sec2") || !strings.Contains(stderr, "--scope") {
		t.Fatalf("exit %d stderr %q; want a refusal listing both candidates", code, stderr)
	}
	for _, s := range *seen {
		if strings.Contains(s, "/references") {
			t.Fatalf("references were requested despite the ambiguity: %v", *seen)
		}
	}
	code, _, stderr = run(t, f, goodKey, "secrets", "used-by", "TOKEN", "--scope", "global")
	if code != 0 {
		t.Fatalf("--scope global: exit %d stderr %q", code, stderr)
	}
}

// TestSecretsUsedByUnknownNameFails: no match is a usage error and asks for nothing else.
func TestSecretsUsedByUnknownNameFails(t *testing.T) {
	f, seen := secretsServer(t, nil)
	code, _, stderr := run(t, f, goodKey, "secrets", "used-by", "NOPE")
	if code == 0 || !strings.Contains(stderr, "no secret named") {
		t.Fatalf("exit %d stderr %q; want a not-found refusal", code, stderr)
	}
	for _, s := range *seen {
		if strings.Contains(s, "/references") {
			t.Fatalf("references requested for an unknown name: %v", *seen)
		}
	}
}

// TestSecretsUsedByIDSkipsTheLookup: --id goes straight to the references route.
func TestSecretsUsedByIDSkipsTheLookup(t *testing.T) {
	f, seen := secretsServer(t, nil)
	code, stdout, stderr := run(t, f, goodKey, "secrets", "used-by", "--id", "sec1")
	if code != 0 || !strings.Contains(stdout, "infra") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	if len(*seen) != 1 {
		t.Fatalf("requests %v; want only the references call", *seen)
	}
}
