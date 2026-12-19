// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

// TestLeakscanFindingsFiltersAndPrints: the status, secret and environment reach the route and each
// finding's secret, class and place are printed.
func TestLeakscanFindingsFiltersAndPrints(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/leakscan/findings": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []map[string]any{
				{"id": "f1", "secretName": "DB_PASS", "class": "leak", "kind": "stack_env", "resourceName": "shop", "status": "open", "location": map[string]any{"path": "POSTGRES_PASSWORD"}},
			}, "total": 1, "page": 1, "perPage": 1000, "totalPages": 1})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "leakscan", "findings", "--status", "open", "--secret", "s1", "--env", "e1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"DB_PASS", "stack_env", "shop", "POSTGRES_PASSWORD"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	q := f.seen()[len(f.seen())-1].URL.Query()
	if q.Get("status") != "open" || q.Get("secretId") != "s1" || q.Get("env") != "e1" {
		t.Fatalf("query = %v", q)
	}
}

// TestLeakscanAckSendsTheReason: an acknowledgement posts the reason to the finding's route, and a
// reason under ten characters is refused before any request.
func TestLeakscanAckSendsTheReason(t *testing.T) {
	var body string
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/leakscan/findings/f1/acknowledge": func(w http.ResponseWriter, b string) {
			body = b
			ok(w, map[string]any{})
		},
	})
	code, _, stderr := run(t, f, goodKey, "leakscan", "ack", "f1", "--reason", "rotated at the provider")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(body, "rotated at the provider") {
		t.Fatalf("body = %s", body)
	}
	before := len(f.seen())
	code, _, _ = run(t, f, goodKey, "leakscan", "ack", "f1", "--reason", "short")
	if code == ExitOK || len(f.seen()) != before {
		t.Fatal("a short reason was sent")
	}
}

// TestLeakscanRunStartsAScan: run posts to the run route.
func TestLeakscanRunStartsAScan(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/leakscan/run": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"runId": "r1"}) },
	})
	code, _, stderr := run(t, f, goodKey, "leakscan", "run")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if f.seen()[len(f.seen())-1].URL.Path != "/api/leakscan/run" {
		t.Fatal("run did not reach the run route")
	}
}
