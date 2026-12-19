// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import "testing"

// TestLogStoreAbsentAndOrdered: no store loaded is a valid state, and two stores resolve to the
// first slug so the host's answer never depends on load order.
func TestLogStoreAbsentAndOrdered(t *testing.T) {
	reg := NewRegistry()
	if _, ok := reg.LogStore(); ok {
		t.Fatal("an empty registry must report no log store")
	}
	if _, ok := reg.KubernetesApplier(); ok {
		t.Fatal("an empty registry must report no Kubernetes applier")
	}
	reg.Set("logging-zeta", []Capability{{Kind: KindLogStore, LabelKey: "z"}})
	reg.Set("logging-alpha", []Capability{{Kind: KindLogStore, LabelKey: "a"}, {Kind: KindKubernetesApply}})
	got, ok := reg.LogStore()
	if !ok || got.Plugin != "logging-alpha" {
		t.Fatalf("want logging-alpha first, got %+v %v", got, ok)
	}
	if a, ok := reg.KubernetesApplier(); !ok || a.Plugin != "logging-alpha" {
		t.Fatalf("want the applier of logging-alpha, got %+v %v", a, ok)
	}
	reg.Remove("logging-alpha")
	reg.Remove("logging-zeta")
	if _, ok := reg.LogStore(); ok {
		t.Fatal("an unloaded store must disappear")
	}
}

// TestLogStoreCarriesFiltersAndNamespace: Parse copies the namespace out for the frontend,
// which titles each filter with it.
func TestLogStoreCarriesFiltersAndNamespace(t *testing.T) {
	manifest := `schema: "mcharbor.plugin/v1"
slug: logging-demo
adds_permissions:
  - key: "demo.query"
consumes_permissions: ["logs.view"]
contributes:
  routes:
    - {method: POST, path: "/api/demo/query", requires_permission: "demo.query"}
    - {method: GET, path: "/api/demo/labels", requires_permission: "demo.query"}
  capabilities:
    - kind: log-store
      i18n_ns: demo
      label_key: store.label
      routes: {query: "/api/demo/query", labels: "/api/demo/labels"}
      filters: [{key: container, label_key: filters.container}]
`
	caps, err := Parse("logging-demo", []byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	if len(caps) != 1 || caps[0].LabelNS != "demo" || len(caps[0].Filters) != 1 || caps[0].Filters[0].Key != "container" {
		t.Fatalf("got %+v", caps)
	}
	if caps[0].RoutePermissions["query"] != "demo.query" || caps[0].RoutePermissions["labels"] != "demo.query" {
		t.Fatalf("route permissions not resolved: %v", caps[0].RoutePermissions)
	}
}
