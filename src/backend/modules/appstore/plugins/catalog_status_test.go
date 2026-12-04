// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type statusRow struct {
	Version string `json:"version"`
	Build   string `json:"build"`
}

// writeStatusPlugin lays down one plugin's manifest and its catalog entry the way
// catalog.sh status reads them.
func writeStatusPlugin(t *testing.T, root, catalog, slug, manifestVersion string, stable, pre []statusRow) {
	t.Helper()
	dir := filepath.Join(root, "src", "plugins", "Plugins", slug)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte("version: \""+manifestVersion+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{"slug": slug}
	if len(stable) > 0 {
		doc["versions"] = stable
	}
	if len(pre) > 0 {
		doc["prerelease_versions"] = pre
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(catalog, slug+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestCatalogStatusReadsBothChannelsForTheManifestVersion drives catalog.sh status on
// a scratch catalog: a prerelease-only entry reads its own stamp (R-11), a stale
// prerelease row reads STALE (R-11), and a fresh row for the manifest version beside an
// older row of the other channel stays current so a default build converges (R-21).
func TestCatalogStatusReadsBothChannelsForTheManifestVersion(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	pythonForCatalog(t)
	script, err := filepath.Abs("../../../../../scripts/development/catalog.sh")
	if err != nil {
		t.Fatal(err)
	}
	root, catalog := t.TempDir(), t.TempDir()
	const newest, old = "202611070100", "202611010100"
	writeStatusPlugin(t, root, catalog, "pre-only", "2026.11.02-rc.1", nil, []statusRow{{"2026.11.02-rc.1", newest}})
	writeStatusPlugin(t, root, catalog, "pre-stale", "2026.11.02-rc.1", []statusRow{{"2026.11.01", newest}}, []statusRow{{"2026.11.02-rc.1", old}})
	writeStatusPlugin(t, root, catalog, "stable-fresh", "2026.11.01", []statusRow{{"2026.11.01", newest}}, []statusRow{{"2026.11.02-rc.1", old}})
	writeStatusPlugin(t, root, catalog, "pre-fresh", "2026.11.02-rc.1", []statusRow{{"2026.11.01", old}}, []statusRow{{"2026.11.02-rc.1", newest}})
	list := filepath.Join(root, "plugins.list")
	if err := os.WriteFile(list, []byte("pre-only\npre-stale\nstable-fresh\npre-fresh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "BUILD"), []byte(newest+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bash, filepath.ToSlash(script), "status")
	cmd.Env = append(os.Environ(),
		"NO_COLOR=1",
		"MCHARBOR_REPO_ROOT="+filepath.ToSlash(root),
		"MCHARBOR_PLUGIN_LIST="+filepath.ToSlash(list),
		"MCHARBOR_PLUGIN_OUTPUT_DIR="+filepath.ToSlash(catalog),
		"MCHARBOR_PYTHON="+pythonForCatalog(t),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("catalog.sh status: %v\n%s", err, out)
	}
	states := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 {
			states[f[0]] = f[1] + " " + f[2]
		}
	}
	want := map[string]string{
		"pre-only":     newest + " current",
		"pre-stale":    old + " STALE",
		"stable-fresh": newest + " current",
		"pre-fresh":    newest + " current",
	}
	for slug, w := range want {
		if states[slug] != w {
			t.Errorf("%s = %q, want %q\n%s", slug, states[slug], w, out)
		}
	}
}
