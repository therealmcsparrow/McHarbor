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

// policyServer answers the list, policy and reveal-request routes of one secret, sec1.
func policyServer(t *testing.T, putStatus int) (*fakeServer, *[]string, map[string]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	bodies := map[string]string{}
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body) //nolint:errcheck // test server
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path)
		bodies[r.Method+" "+r.URL.Path] = string(raw)
		mu.Unlock()
		switch r.Method + " " + strings.TrimSuffix(r.URL.Path, "/") {
		case "GET /api/secrets":
			ok(w, map[string]any{"items": []map[string]any{{"id": "sec1", "name": "DB_ROOT", "scope": "global"}}, "total": 1})
		case "GET /api/secrets/sec1/policy":
			ok(w, map[string]any{"secretId": "sec1", "revealMode": "default", "revealApprovers": 1, "onExpiry": "block",
				"usePrincipals": []map[string]string{{"type": "role", "id": "ops"}}})
		case "PUT /api/secrets/sec1/policy":
			if putStatus == http.StatusAccepted {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusAccepted)
				warnErr(json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"applied": false, "approvalId": "appr7"}}))
				return
			}
			ok(w, map[string]any{"applied": true})
		case "POST /api/secrets/sec1/reveal-requests":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			warnErr(json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"approvalId": "appr9", "expiresAt": "2026-12-20T10:00:00Z"}}))
		case "DELETE /api/secrets/sec1/reveal-requests/appr9":
			ok(w, map[string]any{"approvalId": "appr9"})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen, bodies
}

// TestSecretsPolicySetChangesOnlyTheFlagsGiven: the PUT keeps what the flags do not name.
func TestSecretsPolicySetChangesOnlyTheFlagsGiven(t *testing.T) {
	f, _, bodies := policyServer(t, http.StatusOK)
	code, stdout, stderr := run(t, f, goodKey, "secrets", "policy", "set", "DB_ROOT", "--reveal", "two-person", "--approvers", "2", "--yes")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(bodies["PUT /api/secrets/sec1/policy"]), &body); err != nil {
		t.Fatalf("PUT body %q: %v", bodies["PUT /api/secrets/sec1/policy"], err)
	}
	if body["revealMode"] != "two_person" || body["revealApprovers"] != float64(2) || body["onExpiry"] != "block" {
		t.Fatalf("PUT body = %v, want two_person/2 with on-expiry kept", body)
	}
	if mustJSON(t, body["usePrincipals"]) != `[{"id":"ops","type":"role"}]` {
		t.Fatalf("use principals = %s, want the current list kept", mustJSON(t, body["usePrincipals"]))
	}
	if !strings.Contains(stdout, "policy changed") {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestSecretsPolicySetPrintsTheHeldApproval(t *testing.T) {
	f, _, _ := policyServer(t, http.StatusAccepted)
	code, stdout, stderr := run(t, f, goodKey, "secrets", "policy", "set", "DB_ROOT", "--reveal", "default", "--yes")
	if code != 0 || !strings.Contains(stdout, "appr7") || !strings.Contains(stdout, "secrets policy apply DB_ROOT --approval appr7") {
		t.Fatalf("exit %d stdout %q stderr %q, want the approval id and the apply command", code, stdout, stderr)
	}
}

func TestSecretsPolicySetRefusesBadFlagsWithoutCalling(t *testing.T) {
	f, seen, _ := policyServer(t, http.StatusOK)
	for _, args := range [][]string{{"--reveal", "sometimes"}, {"--approvers", "4"}, {"--on-expiry", "panic"}, {}} {
		code, _, _ := run(t, f, goodKey, append([]string{"secrets", "policy", "set", "DB_ROOT", "--yes"}, args...)...)
		if code == 0 {
			t.Fatalf("%v was accepted", args)
		}
	}
	for _, s := range *seen {
		if strings.HasPrefix(s, "PUT") {
			t.Fatalf("a refused policy was sent: %v", *seen)
		}
	}
}

func TestSecretsRevealRequestPrintsTheApprovalAndTheBrowserStep(t *testing.T) {
	f, seen, bodies := policyServer(t, http.StatusOK)
	code, _, _ := run(t, f, goodKey, "secrets", "reveal", "request", "DB_ROOT", "--reason", "short")
	if code == 0 {
		t.Fatal("a reason under 10 characters was accepted")
	}
	for _, s := range *seen {
		if strings.HasPrefix(s, "POST") {
			t.Fatalf("a refused request was sent: %v", *seen)
		}
	}
	code, stdout, stderr := run(t, f, goodKey, "secrets", "reveal", "request", "DB_ROOT", "--reason", "restore drill, ticket OPS-112")
	if code != 0 || !strings.Contains(stdout, "appr9") || !strings.Contains(stdout, "browser") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	if !strings.Contains(bodies["POST /api/secrets/sec1/reveal-requests"], "OPS-112") {
		t.Fatalf("request body = %q", bodies["POST /api/secrets/sec1/reveal-requests"])
	}
	if strings.Contains(stdout, "value") {
		t.Fatalf("the CLI talks about a value: %q", stdout)
	}
	code, _, stderr = run(t, f, goodKey, "secrets", "reveal", "cancel", "DB_ROOT", "--approval", "appr9")
	if code != 0 {
		t.Fatalf("cancel exit %d stderr %q", code, stderr)
	}
}
