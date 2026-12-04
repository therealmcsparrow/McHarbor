// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func explainServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/ai/explain": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{
				"summary":  "The container was OOM killed.",
				"evidence": []any{map[string]any{"id": "state", "label": "Container state", "cited": true}},
				"suggestions": []any{map[string]any{
					"action": "restart", "label": "Restart container", "permission": "containers.manage",
				}},
			})
		},
	})
}

func TestExplainContainerPrintsSummaryEvidenceAndSuggestionsWithoutRunningThem(t *testing.T) {
	f := explainServer(t)
	code, stdout, stderr := run(t, f, goodKey, "explain", "container", "web", "--error", "exit 137")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"OOM killed", "* state", "containers.manage"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output missing %q:\n%s", want, stdout)
		}
	}
	body := f.bodies["POST /api/ai/explain"]
	if !strings.Contains(body, `"id":"web"`) || !strings.Contains(body, `"error":"exit 137"`) {
		t.Errorf("body = %s", body)
	}
	if n := len(f.seen()); n != 1 {
		t.Errorf("made %d requests; suggestions must never be executed", n)
	}
}

func TestExplainContainerRefusesBadTargetBeforeAnyRequest(t *testing.T) {
	f := explainServer(t)
	if code, _, _ := run(t, f, goodKey, "explain", "container", "../x"); code != ExitUsage {
		t.Fatalf("exit %d, want usage", code)
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("a refused command reached the server %d times", n)
	}
}
