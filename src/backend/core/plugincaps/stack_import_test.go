// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStackImportersBySubjectInSlugOrder: no importer loaded is a valid state, the lookup is by
// subject only (no slug), two providers come back in slug order, and an unloaded one disappears.
func TestStackImportersBySubjectInSlugOrder(t *testing.T) {
	reg := NewRegistry()
	if got := reg.StackImporters(StackImportSwarm); len(got) != 0 {
		t.Fatalf("an empty registry must list no importer, got %+v", got)
	}
	reg.Set("addon-zeta", []Capability{{Kind: KindStackImport, SubjectType: StackImportSwarm}})
	reg.Set("addon-alpha", []Capability{
		{Kind: KindStackImport, SubjectType: StackImportKubernetes},
		{Kind: KindStackImport, SubjectType: StackImportSwarm},
		{Kind: KindLogStore},
	})
	swarm := reg.StackImporters(StackImportSwarm)
	if len(swarm) != 2 || swarm[0].Plugin != "addon-alpha" || swarm[1].Plugin != "addon-zeta" {
		t.Fatalf("want alpha then zeta for swarm, got %+v", swarm)
	}
	if k := reg.StackImporters(StackImportKubernetes); len(k) != 1 || k[0].Plugin != "addon-alpha" {
		t.Fatalf("want only alpha for kubernetes, got %+v", k)
	}
	reg.Remove("addon-alpha")
	if k := reg.StackImporters(StackImportKubernetes); len(k) != 0 {
		t.Fatalf("an unloaded importer must disappear, got %+v", k)
	}
}

// TestStackImportResolvesRouteKeysAndLabelNamespace: Parse copies each route's own key and the
// label namespace out, so the importer gates on the key the plugin itself enforces.
func TestStackImportResolvesRouteKeysAndLabelNamespace(t *testing.T) {
	manifest := []byte(`schema: "mcharbor.plugin/v1"
slug: addon-demo
adds_permissions:
  - key: "demo.view"
  - key: "demo.stacks.manage"
contributes:
  routes:
    - method: POST
      path: "/api/demo/stacks/import"
      requires_permission: "demo.stacks.manage"
    - method: GET
      path: "/api/demo/clusters"
      requires_permission: "demo.view"
  capabilities:
    - kind: stack-import
      subject_type: kubernetes
      i18n_ns: demo
      label_key: stackImport.label
      routes: {import: "/api/demo/stacks/import", targets: "/api/demo/clusters"}
`)
	caps, err := Parse("addon-demo", manifest)
	if err != nil {
		t.Fatal(err)
	}
	c := caps[0]
	if c.RoutePermissions["import"] != "demo.stacks.manage" || c.RoutePermissions["targets"] != "demo.view" {
		t.Fatalf("route keys not resolved: %+v", c.RoutePermissions)
	}
	if c.LabelNS != "demo" {
		t.Fatalf("label namespace not copied out: %q", c.LabelNS)
	}
	if !StackImportNeedsTarget(c.SubjectType) || StackImportNeedsTarget(StackImportSwarm) {
		t.Fatal("only a Kubernetes import needs a target")
	}
}

// TestShippedStackImportLabelsResolveInAllSixLocales: the importer review titles each provider by
// its declared label in the plugin's own bundle, so a key missing from a locale would print raw.
func TestShippedStackImportLabelsResolveInAllSixLocales(t *testing.T) {
	root := filepath.Join("..", "..", "..", "plugins", "Plugins")
	dirs, err := os.ReadDir(root)
	if err != nil {
		t.Skipf("plugin source tree not readable at %s: %v", root, err)
	}
	subjects := map[string]bool{}
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(root, d.Name(), "plugin.yaml"))
		if err != nil {
			continue
		}
		caps, err := Parse(d.Name(), raw)
		if err != nil {
			continue
		}
		for _, c := range caps {
			if c.Kind != KindStackImport {
				continue
			}
			subjects[c.SubjectType] = true
			for _, lang := range []string{"en", "nl", "de", "es", "fr", "pt"} {
				if bundleText(t, filepath.Join(root, d.Name(), "i18n", lang, c.LabelNS+".json"), c.LabelKey) == "" {
					t.Errorf("%s %s/%s.json has no %s", d.Name(), lang, c.LabelNS, c.LabelKey)
				}
			}
		}
	}
	for _, s := range StackImportSubjects {
		if !subjects[s] {
			t.Errorf("no bundled plugin declares a stack-import for %s", s)
		}
	}
}
