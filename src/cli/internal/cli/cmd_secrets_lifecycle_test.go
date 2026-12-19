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

// lifecycleServer answers the list, PATCH and folder-grant routes and records what it was sent.
func lifecycleServer(t *testing.T) (*fakeServer, *[]string, map[string]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	bodies := map[string]string{}
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body) //nolint:errcheck // test server
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		bodies[r.Method+" "+r.URL.Path] = string(raw)
		mu.Unlock()
		switch r.Method + " " + strings.TrimSuffix(r.URL.Path, "/") {
		case "GET /api/secrets":
			ok(w, map[string]any{"items": []map[string]any{{"id": "sec1", "name": "DB_PASSWORD", "scope": "global", "group": "prod/db", "tags": []string{"pci"}}}, "total": 1})
		case "PATCH /api/secrets/sec1":
			ok(w, map[string]any{"id": "sec1", "name": "DB_PASSWORD"})
		case "PUT /api/secrets/folders/grants":
			ok(w, []map[string]any{})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen, bodies
}

// TestSecretsSetSendsOnlyTheFlagsGiven: the PATCH carries exactly the lifecycle fields set, in the
// server's shape (days as a number, tags as a list, the folder as group).
func TestSecretsSetSendsOnlyTheFlagsGiven(t *testing.T) {
	f, _, bodies := lifecycleServer(t)
	code, _, stderr := run(t, f, goodKey, "secrets", "set", "DB_PASSWORD", "--expires", "2027-03-31", "--rotate-every", "90d", "--tag", "prod", "--folder", "prod/db")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(bodies["PATCH /api/secrets/sec1"]), &body); err != nil {
		t.Fatalf("PATCH body %q: %v", bodies["PATCH /api/secrets/sec1"], err)
	}
	want := map[string]any{"expiresAt": "2027-03-31", "rotateEveryDays": float64(90), "tags": []any{"prod"}, "group": "prod/db"}
	if len(body) != len(want) {
		t.Fatalf("PATCH body = %v, want %v", body, want)
	}
	for k, v := range want {
		if got := mustJSON(t, body[k]); got != mustJSON(t, v) {
			t.Errorf("%s = %s, want %s", k, got, mustJSON(t, v))
		}
	}
}

func TestSecretsSetRefusesABadIntervalWithoutCalling(t *testing.T) {
	f, seen, _ := lifecycleServer(t)
	code, _, stderr := run(t, f, goodKey, "secrets", "set", "DB_PASSWORD", "--rotate-every", "5000")
	if code == 0 || !strings.Contains(stderr, "--rotate-every") {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	for _, s := range *seen {
		if strings.HasPrefix(s, "PATCH") {
			t.Fatalf("a refused interval was sent: %v", *seen)
		}
	}
}

func TestSecretsListPassesFolderTagAndDue(t *testing.T) {
	f, seen, _ := lifecycleServer(t)
	code, stdout, stderr := run(t, f, goodKey, "secrets", "list", "--due", "rotation", "--tag", "pci", "--folder", "prod")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	joined := strings.Join(*seen, "\n")
	for _, want := range []string{"due=rotation", "tag=pci", "folder=prod"} {
		if !strings.Contains(joined, want) {
			t.Errorf("requests %v missing %s", *seen, want)
		}
	}
	if !strings.Contains(stdout, "prod/db") {
		t.Errorf("stdout missing the folder:\n%s", stdout)
	}
	if code, _, _ := run(t, f, goodKey, "secrets", "list", "--due", "soon"); code == 0 {
		t.Error("an unknown --due was accepted")
	}
}

func TestSecretsFolderAccessSetSendsTheGrants(t *testing.T) {
	f, _, bodies := lifecycleServer(t)
	code, _, stderr := run(t, f, goodKey, "--yes", "secrets", "folder", "access", "set", "prod/db", "--grant", "role:r1:view", "--grant", "user:u1:reveal")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	want := `{"grants":[{"action":"view","principalId":"r1","principalType":"role"},{"action":"reveal","principalId":"u1","principalType":"user"}],"path":"prod/db"}`
	if got := bodies["PUT /api/secrets/folders/grants"]; got != want {
		t.Fatalf("PUT body = %s, want %s", got, want)
	}
	if code, _, _ := run(t, f, goodKey, "--yes", "secrets", "folder", "access", "set", "x", "--grant", "group:g:view"); code == 0 {
		t.Error("a group principal was accepted")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
