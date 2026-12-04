// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package api_test

import (
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
)

// coreForbiddenPrefixes are the trees core must never import: a feature module,
// or the composition root that wires modules together (modular-core.md sentence 1).
var coreForbiddenPrefixes = []string{
	"github.com/therealmcsparrow/mcharbor/modules/",
	"github.com/therealmcsparrow/mcharbor/internal/bootstrap",
}

// coreModuleAllowlist holds the core -> module imports that existed when the
// check was frozen on 2026-12-03, keyed "core/x -> modules/y". It was empty then
// and may only shrink; an entry that no longer exists fails until it is deleted.
var coreModuleAllowlist = map[string]string{}

// coreModuleImports returns every "core/x -> <forbidden>" edge, test imports included,
// because a core test importing a module drags the module into core's build graph.
func coreModuleImports(t *testing.T) []string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "list", "-e", "-f",
		`{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}`, "./core/...")
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=auto")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./core/...: %v", err)
	}
	return forbiddenCoreEdges(strings.Split(strings.TrimSpace(string(out)), "\n"))
}

// forbiddenCoreEdges turns `go list` lines into sorted, de-duplicated forbidden edges.
func forbiddenCoreEdges(lines []string) []string {
	seen := map[string]bool{}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], corePackagePrefix) {
			continue
		}
		from := shortCore(fields[0])
		for _, imp := range fields[1:] {
			for _, prefix := range coreForbiddenPrefixes {
				if strings.HasPrefix(imp, prefix) {
					seen[from+" -> "+strings.TrimPrefix(imp, "github.com/therealmcsparrow/mcharbor/")] = true
				}
			}
		}
	}
	edges := make([]string, 0, len(seen))
	for e := range seen {
		edges = append(edges, e)
	}
	sort.Strings(edges)
	return edges
}

// TestCoreNoModules fails when a core package imports a feature module or
// internal/bootstrap outside coreModuleAllowlist.
func TestCoreNoModules(t *testing.T) {
	live := map[string]bool{}
	var bad []string
	for _, e := range coreModuleImports(t) {
		live[e] = true
		if _, ok := coreModuleAllowlist[e]; !ok {
			bad = append(bad, e)
		}
	}
	for e := range coreModuleAllowlist {
		if !live[e] {
			bad = append(bad, "stale allowlist entry (delete it): "+e)
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Errorf("core must not import modules/ or internal/bootstrap; publish a contract, registry or hook instead (modular-core.md):\n  %s", strings.Join(bad, "\n  "))
	}
}

// TestForbiddenCoreEdges pins the matcher: module and bootstrap imports count, an
// internal utility and a module importing core do not.
func TestForbiddenCoreEdges(t *testing.T) {
	m := "github.com/therealmcsparrow/mcharbor/"
	got := forbiddenCoreEdges([]string{
		m + "core/a " + m + "modules/x " + m + "internal/closeutil " + m + "modules/x/sub",
		m + "core/b " + m + "internal/bootstrap",
		m + "modules/y " + m + "core/a",
	})
	want := "core/a -> modules/x|core/a -> modules/x/sub|core/b -> internal/bootstrap"
	if strings.Join(got, "|") != want {
		t.Errorf("forbiddenCoreEdges = %v, want %s", got, want)
	}
}
