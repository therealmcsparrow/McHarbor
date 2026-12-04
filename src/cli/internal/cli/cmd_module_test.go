// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestModuleListPrintsBootOrderAndDependencies(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/system/modules": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{
				"modules": []map[string]any{
					{"name": "stacks", "provides": []string{"stacks", "stacks.service"}, "requires": []string{"app"}, "optional": []string{}},
					{"name": "gitops", "provides": []string{}, "requires": []string{"app", "stacks"}, "optional": []string{}},
				},
				"supplied": []string{"app"},
			})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "module", "list")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"MODULE", "stacks, stacks.service", "app, stacks"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	if s, g := strings.Index(stdout, "stacks, stacks.service"), strings.Index(stdout, "gitops"); s < 0 || g < 0 || g < s {
		t.Fatalf("modules are not in boot order:\n%s", stdout)
	}
}

func TestModuleListSurfacesAPermissionRefusal(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/system/modules": func(w http.ResponseWriter, _ string) {
			fail(w, http.StatusForbidden, "err.rbac.permission_denied", "You do not have permission to perform this action")
		},
	})
	code, _, _ := run(t, f, goodKey, "module", "list")
	if code == ExitOK {
		t.Fatal("a 403 from the server must not exit 0")
	}
}

func TestModuleListShowsHostSuppliedKeys(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/system/modules": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{
				"modules":  []map[string]any{{"name": "stacks", "provides": []string{}, "requires": []string{"app"}, "optional": []string{}}},
				"supplied": []string{"app", "db"},
			})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "module", "list")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "Supplied by the host before any module boots: app, db") {
		t.Errorf("table lacks the supplied keys:\n%s", stdout)
	}
	code, stdout, stderr = run(t, f, goodKey, "module", "list", "--supplied")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "KEY") || !strings.Contains(stdout, "db") || strings.Contains(stdout, "stacks") {
		t.Errorf("--supplied must list only the supplied keys:\n%s", stdout)
	}
}
