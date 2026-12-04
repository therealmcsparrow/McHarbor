// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"testing"
)

func statusPageDomainServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/status-pages": func(w http.ResponseWriter, _ string) {
			ok(w, []any{map[string]any{"id": "p1", "slug": "main", "title": "Main", "published": true}})
		},
		"PUT /api/status-pages/p1/hostname":    func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "p1"}) },
		"DELETE /api/status-pages/p1/hostname": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "p1"}) },
	})
}

func TestStatusPageDomainSetSendsTheHostname(t *testing.T) {
	f := statusPageDomainServer(t)
	if code, _, stderr := run(t, f, goodKey, "status-page", "domain", "set", "main", "status.example.com", "--yes"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/status-pages/p1/hostname"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["hostname"] != "status.example.com" {
		t.Fatalf("body = %v", body)
	}
}

func TestStatusPageDomainChangesNeedConfirmationAndAPage(t *testing.T) {
	f := statusPageDomainServer(t)
	if code, _, _ := run(t, f, goodKey, "status-page", "domain", "clear", "main"); code == ExitOK {
		t.Fatal("clearing a domain without --yes must not succeed")
	}
	if _, ok := f.bodies["DELETE /api/status-pages/p1/hostname"]; ok {
		t.Fatal("the request was sent without confirmation")
	}
	if code, _, _ := run(t, f, goodKey, "status-page", "domain", "clear", "nope", "--yes"); code != ExitUsage {
		t.Fatalf("an unknown page must be a usage error, got %d", code)
	}
	if code, _, stderr := run(t, f, goodKey, "status-page", "domain", "clear", "main", "--yes"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}
