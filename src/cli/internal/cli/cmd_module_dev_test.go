// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func moduleCheckout(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, d := range []string{"src/backend/modules", "src/frontend/modules"} {
		if err := os.MkdirAll(filepath.Join(repo, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func TestModuleDevNewWritesTheSkeleton(t *testing.T) {
	repo := moduleCheckout(t)
	code, out, stderr := run(t, nil, "", "module", "dev", "new", "asset_tags", "--repo", repo)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, stderr)
	}
	backend := filepath.Join(repo, "src", "backend", "modules", "asset_tags")
	for _, f := range []string{"module.go", "routes.go", "handler.go", "service.go", "permissions.go", "codes.go"} {
		body, err := os.ReadFile(filepath.Join(backend, f))
		if err != nil {
			t.Fatalf("%s did not land: %v", f, err)
		}
		if !strings.HasPrefix(string(body), "// Copyright (c) 2026 McSparrow.") {
			t.Errorf("%s lacks the copyright header", f)
		}
		if strings.Contains(string(body), "__") {
			t.Errorf("%s still holds a placeholder", f)
		}
		if formatted, err := format.Source(body); err != nil || string(formatted) != string(body) {
			t.Errorf("%s is not gofmt-clean (err %v)", f, err)
		}
	}
	assertContains(t, filepath.Join(backend, "module.go"), `module.Legacy("asset_tags", router.AppKey, Mount)`)
	assertContains(t, filepath.Join(backend, "permissions.go"), `PermAssetTagsView rbac.Permission = "asset_tags.view"`)
	assertContains(t, filepath.Join(backend, "routes.go"), `r.Route("/asset-tags"`)
	assertContains(t, filepath.Join(backend, "permissions.go"), "// PermAssetTagsManage ")
	ts := filepath.Join(repo, "src", "frontend", "modules", "asset_tags", "module.ts")
	assertContains(t, ts, "id: 'asset_tags'")
	assertContains(t, ts, "// Copyright (c) 2026 McSparrow.")
	for _, want := range []string{"go generate ./internal/modules/", "node scripts/rbac/gen-permission-keys.mjs"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not tell the user to run %q:\n%s", want, out)
		}
	}

	if code, _, stderr := run(t, nil, "", "module", "dev", "new", "asset_tags", "--repo", repo); code != ExitUsage || !strings.Contains(stderr, "already exists") {
		t.Fatalf("an existing module must be refused: exit %d, %q", code, stderr)
	}
	for _, bad := range []string{"Asset", "1abc", "a-b", "a b", "type", "func", "go", "map", "range", "testdata", "internal", "vendor"} {
		if code, _, stderr := run(t, nil, "", "module", "dev", "new", bad, "--repo", repo); code != ExitUsage || !strings.Contains(stderr, "must ") {
			t.Fatalf("name %q must be refused: exit %d, %q", bad, code, stderr)
		}
		if _, err := os.Stat(filepath.Join(repo, "src", "backend", "modules", bad)); err == nil {
			t.Fatalf("a refused name %q still created a directory", bad)
		}
	}
}

// TestModuleDevNewGeneratesAModuleThatCompiles builds the generated backend package against the real
// host through a go build overlay, so nothing is written into the checkout.
func TestModuleDevNewGeneratesAModuleThatCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles against the backend module")
	}
	backendDir, err := filepath.Abs(filepath.Join("..", "..", "..", "backend"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(backendDir, "go.mod")); err != nil {
		t.Skip("no backend checkout beside the CLI")
	}
	repo := moduleCheckout(t)
	if code, out, stderr := run(t, nil, "", "module", "dev", "new", "zzprobe", "--repo", repo); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, stderr)
	}
	src := filepath.Join(repo, "src", "backend", "modules", "zzprobe")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{}
	for _, e := range entries {
		replace[filepath.Join(backendDir, "modules", "zzprobe", e.Name())] = filepath.Join(src, e.Name())
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	overlayFile := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(overlayFile, overlay, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"build", "-overlay", overlayFile, "./modules/zzprobe/"}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = backendDir
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=auto", "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", args[0], err, out)
		}
	}
}
