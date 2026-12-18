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

type vaultUXServer struct {
	*fakeServer
	mu      sync.Mutex
	bodies  map[string][]map[string]any
	queries map[string][]string
}

func newVaultUXServer(t *testing.T) *vaultUXServer {
	t.Helper()
	s := &vaultUXServer{bodies: map[string][]map[string]any{}, queries: map[string][]string{}}
	record := func(r *http.Request) map[string]any {
		var body map[string]any
		if raw := valueOr(io.ReadAll(r.Body)); len(raw) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Errorf("bad body: %v", err)
			}
		}
		s.mu.Lock()
		s.bodies[r.Method+" "+r.URL.Path] = append(s.bodies[r.Method+" "+r.URL.Path], body)
		s.queries[r.URL.Path] = append(s.queries[r.URL.Path], r.URL.RawQuery)
		s.mu.Unlock()
		return body
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case r.URL.Path == "/api/stacks/web/env-vars/vault" && r.Method == http.MethodPost:
			record(r)
			ok(w, map[string]any{"keys": []string{"DB_PASSWORD"}, "vaulted": []string{"WEB_DB_PASSWORD"}, "linked": []string{}, "vaultScope": "stack"})
		case r.URL.Path == "/api/secrets/settings" && r.Method == http.MethodGet:
			record(r)
			ok(w, map[string]any{"soloReveal": false})
		case r.URL.Path == "/api/secrets/settings" && r.Method == http.MethodPut:
			body := record(r)
			if body["soloReveal"] == true {
				fail(w, http.StatusForbidden, "err.auth.sudo_required", "step-up required")
				return
			}
			ok(w, body)
		case r.URL.Path == "/api/secrets/usage":
			record(r)
			ok(w, []map[string]any{{"name": "DB_PASSWORD", "scope": "stack", "field": "DB_PASSWORD", "appliedVersion": 1, "currentVersion": 2, "stale": true}})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

func TestStackEnvVaultSendsKeysAndNamesOnly(t *testing.T) {
	s := newVaultUXServer(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "--env", "env7", "stack", "env", "vault", "web", "DB_PASSWORD", "API_TOKEN=Web_Api", "--scope", "environment")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bodies := s.bodies["POST /api/stacks/web/env-vars/vault"]
	if len(bodies) != 1 {
		t.Fatalf("posts = %v", s.bodies)
	}
	raw, err := json.Marshal(bodies[0])
	if err != nil {
		t.Fatal(err)
	}
	// The name goes as typed: rewriting it could link a different secret than the one named.
	want := `{"rows":[{"key":"DB_PASSWORD","link":false,"name":""},{"key":"API_TOKEN","link":false,"name":"Web_Api"}],"scope":"environment"}`
	if string(raw) != want {
		t.Fatalf("body = %s, want %s", raw, want)
	}
	if q := s.queries["/api/stacks/web/env-vars/vault"]; len(q) != 1 || !strings.Contains(q[0], "env=env7") {
		t.Fatalf("lost --env: %v", q)
	}
}

func TestStackEnvVaultLinkSendsAcceptDifferent(t *testing.T) {
	s := newVaultUXServer(t)
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "env", "vault", "web", "DB_PASSWORD=SHARED_DB", "--link", "--accept-different"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.bodies["POST /api/stacks/web/env-vars/vault"][0])
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rows":[{"acceptDifferent":true,"key":"DB_PASSWORD","link":true,"name":"SHARED_DB"}],"scope":"stack"}`
	if string(raw) != want {
		t.Fatalf("body = %s, want %s", raw, want)
	}
}

func TestStackEnvVaultRefusesBadInputBeforeAnyRequest(t *testing.T) {
	s := newVaultUXServer(t)
	for name, args := range map[string][]string{
		"bad key":             {"web", "1BAD"},
		"bad scope":           {"web", "DB_PASSWORD", "--scope", "global"},
		"twice":               {"web", "A", "A=B"},
		"no keys":             {"web"},
		"accept without link": {"web", "A", "--accept-different"},
	} {
		if code, _, _ := run(t, s.fakeServer, goodKey, append([]string{"stack", "env", "vault"}, args...)...); code != ExitUsage {
			t.Errorf("%s: exit %d, want a usage error", name, code)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.bodies) != 0 {
		t.Fatalf("a refused command reached the server: %v", s.bodies)
	}
}

func TestSecretsSettingsGetAndSet(t *testing.T) {
	s := newVaultUXServer(t)
	if code, stdout, stderr := run(t, s.fakeServer, goodKey, "secrets", "settings", "get"); code != ExitOK || !strings.Contains(stdout, "Solo reveal:  no") {
		t.Fatalf("get: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "secrets", "settings", "set", "--solo-reveal", "off"); code != ExitOK {
		t.Fatalf("set off: exit %d: %s", code, stderr)
	}
	if code, _, _ := run(t, s.fakeServer, goodKey, "--yes", "secrets", "settings", "set", "--solo-reveal", "on"); code == ExitOK {
		t.Fatal("set on must surface the server's step-up refusal")
	}
	if code, _, _ := run(t, s.fakeServer, goodKey, "secrets", "settings", "set", "--solo-reveal", "maybe"); code != ExitUsage {
		t.Fatalf("bad value: exit %d, want a usage error", code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	puts := s.bodies["PUT /api/secrets/settings"]
	if len(puts) != 2 || puts[0]["soloReveal"] != false || puts[1]["soloReveal"] != true {
		t.Fatalf("puts = %v", puts)
	}
}

func TestSecretsUsedByResource(t *testing.T) {
	s := newVaultUXServer(t)
	code, stdout, stderr := run(t, s.fakeServer, goodKey, "--env", "env7", "secrets", "used-by", "--resource", "stack:web")
	if code != ExitOK || !strings.Contains(stdout, "DB_PASSWORD") || !strings.Contains(stdout, "yes") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	s.mu.Lock()
	q := s.queries["/api/secrets/usage"]
	s.mu.Unlock()
	if len(q) != 1 || !strings.Contains(q[0], "resourceType=stack") || !strings.Contains(q[0], "resourceId=web") || !strings.Contains(q[0], "env=env7") {
		t.Fatalf("query = %v", q)
	}
	for _, bad := range []string{"stack", "bucket:x", "link::x"} {
		if code, _, _ := run(t, s.fakeServer, goodKey, "secrets", "used-by", "--resource", bad); code != ExitUsage {
			t.Errorf("--resource %q: exit %d, want a usage error", bad, code)
		}
	}
	if code, _, _ := run(t, s.fakeServer, goodKey, "secrets", "used-by", "X", "--resource", "stack:web"); code != ExitUsage {
		t.Error("--resource with a name must be a usage error")
	}
}

func TestParseUsageResourceKeepsTheLinkTable(t *testing.T) {
	typ, id, err := parseUsageResource("link:registries:reg1")
	if err != nil || typ != "link:registries" || id != "reg1" {
		t.Fatalf("got %q %q %v", typ, id, err)
	}
}
