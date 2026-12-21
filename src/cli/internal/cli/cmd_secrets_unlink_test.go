// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func unlinkServer(t *testing.T, seen *[]string) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/secrets": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []map[string]any{{"id": "sec1", "name": "REGISTRY_GHCR", "scope": "global"}}, "total": 1})
		},
		"DELETE /api/secrets/sec1/references/ref1": func(w http.ResponseWriter, _ string) {
			*seen = append(*seen, "unlinked")
			ok(w, map[string]any{"unlinked": true})
		},
	})
}

func TestSecretsUnlinkClearsExactlyThatReference(t *testing.T) {
	var seen []string
	code, _, errOut := run(t, unlinkServer(t, &seen), goodKey, "secrets", "unlink", "REGISTRY_GHCR", "ref1", "--yes")
	if code != 0 || len(seen) != 1 {
		t.Fatalf("exit %d err %q seen %v", code, errOut, seen)
	}
}

func TestSecretsUnlinkByIDTakesOnlyTheReference(t *testing.T) {
	var seen []string
	if code, _, errOut := run(t, unlinkServer(t, &seen), goodKey, "secrets", "unlink", "--id", "sec1", "ref1", "--yes"); code != 0 || len(seen) != 1 {
		t.Fatalf("exit %d err %q seen %v", code, errOut, seen)
	}
	if code, _, errOut := run(t, unlinkServer(t, &seen), goodKey, "secrets", "unlink", "--id", "sec1", "REGISTRY_GHCR", "ref1", "--yes"); code == 0 || !strings.Contains(errOut, "only the reference id") {
		t.Fatalf("exit %d err %q; want a usage error", code, errOut)
	}
}

func TestSecretsUnlinkNeedsTheKeyAndNamesIt(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/secrets": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []map[string]any{{"id": "sec1", "name": "REGISTRY_GHCR", "scope": "global"}}, "total": 1})
		},
	})
	code, _, errOut := run(t, f, goodKey, "secrets", "unlink", "REGISTRY_GHCR", "ref1", "--yes")
	if code != ExitForbidden || !strings.Contains(errOut, "secrets.manage") {
		t.Fatalf("exit %d err %q; want forbidden naming secrets.manage", code, errOut)
	}
}
