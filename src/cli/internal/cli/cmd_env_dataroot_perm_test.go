// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestDataRootSetForbiddenNamesTheKey(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/validate": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"errors": []any{}, "warnings": []any{}})
		},
	})
	code, _, errOut := run(t, f, goodKey, "env", "data-root", "set", "k3x9", "/srv/b", "--yes")
	if code != ExitForbidden || !strings.Contains(errOut, "environments.manage") {
		t.Fatalf("exit %d, stderr %q; want forbidden naming environments.manage", code, errOut)
	}
}
