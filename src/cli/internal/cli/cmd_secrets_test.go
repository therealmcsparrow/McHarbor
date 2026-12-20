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

// failEnvironments makes the fake server refuse the environments list, for the fallback test.
var failEnvironments bool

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
		case "/api/environments":
			if failEnvironments {
				fail(w, http.StatusInternalServerError, "err.internal", "environments are down")
				return
			}
			ok(w, []map[string]any{{"id": "env1", "name": "Production"}})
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
	for _, s := range *seen {
		if strings.Contains(s, "/api/secrets?") {
			t.Fatalf("requests %v; --id must not look the name up", *seen)
		}
	}
}

// TestSecretsUsedByFallsBackToIdsWhenEnvironmentsFail: the references still print, with ids and a note.
func TestSecretsUsedByFallsBackToIdsWhenEnvironmentsFail(t *testing.T) {
	failEnvironments = true
	t.Cleanup(func() { failEnvironments = false })
	f, _ := secretsServer(t, nil)
	code, stdout, stderr := run(t, f, goodKey, "secrets", "used-by", "--id", "sec1")
	if code != 0 {
		t.Fatalf("exit %d stderr %q; the references were readable", code, stderr)
	}
	if !strings.Contains(stdout, "env1") || !strings.Contains(stdout, "infra") {
		t.Errorf("stdout should list the references with the environment id:\n%s", stdout)
	}
	if !strings.Contains(stderr, "environment names could not be read") {
		t.Errorf("stderr should carry the note, got %q", stderr)
	}
}

// TestSecretsUsedByShowsTheEnvironmentName: the ENVIRONMENT column carries the name, not the id,
// while json output keeps the raw reference.
func TestSecretsUsedByShowsTheEnvironmentName(t *testing.T) {
	f, _ := secretsServer(t, nil)
	code, stdout, stderr := run(t, f, goodKey, "secrets", "used-by", "--id", "sec1")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "Production") || strings.Contains(stdout, "env1") {
		t.Errorf("table should show the environment name only:\n%s", stdout)
	}

	code, stdout, stderr = run(t, f, goodKey, "secrets", "used-by", "--id", "sec1", "-o", "json")
	if code != 0 {
		t.Fatalf("json exit %d stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, `"environmentId"`) || !strings.Contains(stdout, "env1") {
		t.Errorf("json output should keep the raw environmentId:\n%s", stdout)
	}
}

// TestReferenceStoreNamesEveryLinkStore: each link store reads as a name, environment TLS links
// included, and a non-link type is shown as is.
func TestReferenceStoreNamesEveryLinkStore(t *testing.T) {
	cases := map[string]string{
		"link:environments": "environment",
		"link:registries":   "registry",
		"link:unknown":      "unknown",
		"stack":             "stack",
	}
	for in, want := range cases {
		if got := referenceStore(in); got != want {
			t.Errorf("referenceStore(%q) = %q, want %q", in, got, want)
		}
	}
}
