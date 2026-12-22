// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestUserPasskeysListAndConfirmedRemove(t *testing.T) {
	removed := 0
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/users/u1/passkeys": func(w http.ResponseWriter, _ string) {
			ok(w, []any{map[string]any{"id": "p1", "name": "laptop", "usable": true, "createdAt": "2026-12-22T10:00:00Z"}})
		},
		"DELETE /api/users/u1/passkeys/p1": func(w http.ResponseWriter, _ string) { removed++; ok(w, nil) },
	})
	if code, out, stderr := run(t, f, goodKey, "user", "passkeys", "list", "u1"); code != ExitOK || !strings.Contains(out, "laptop") {
		t.Fatalf("list: exit %d, %q %s", code, out, stderr)
	}
	if code, _, _ := run(t, f, goodKey, "user", "passkeys", "remove", "u1", "p1", "--yes"); code == ExitOK || removed != 0 {
		t.Fatalf("an irreversible removal ran without --confirm: exit %d, removed %d", code, removed)
	}
	if code, _, stderr := run(t, f, goodKey, "user", "passkeys", "remove", "u1", "p1", "--confirm", "p1"); code != ExitOK || removed != 1 {
		t.Fatalf("remove: exit %d, removed %d: %s", code, removed, stderr)
	}
}
