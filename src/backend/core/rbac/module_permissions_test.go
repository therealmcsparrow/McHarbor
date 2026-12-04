// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"errors"
	"testing"
)

func entry(key string) PermissionEntry {
	return PermissionEntry{Key: Permission(key), Category: "t", Action: "view", Description: "d", Scope: "global"}
}

func TestModulePermissionRegistryIsEmptyByDefault(t *testing.T) {
	r := NewModulePermissionRegistry()
	if got := r.Entries(); len(got) != 0 {
		t.Fatalf("a new registry lists %d entries", len(got))
	}
	if r.Owner("anything.view") != "" {
		t.Fatal("an empty registry names an owner")
	}
}

// TestModulePermissionRegistryOrderIgnoresInitOrder registers in reverse name order and
// expects module-name order, so the catalog does not depend on which init() ran first.
func TestModulePermissionRegistryOrderIgnoresInitOrder(t *testing.T) {
	r := NewModulePermissionRegistry()
	for _, step := range []struct {
		mod  string
		keys []string
	}{
		{"zeta", []string{"zeta_t.b", "zeta_t.a"}}, {"theta", []string{"theta_t.view"}},
		{"delta", []string{"delta_t.view"}}, {"beta", []string{"beta_t.view"}}, {"alpha", []string{"alpha_t.view"}},
	} {
		var es []PermissionEntry
		for _, k := range step.keys {
			es = append(es, entry(k))
		}
		if err := r.RegisterModule(step.mod, es...); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, e := range r.Entries() {
		got = append(got, e.Module+":"+string(e.Entry.Key))
	}
	want := []string{
		"alpha:alpha_t.view", "beta:beta_t.view", "delta:delta_t.view", "theta:theta_t.view",
		"zeta:zeta_t.b", "zeta:zeta_t.a",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestModulePermissionRegistryRefusesDuplicates(t *testing.T) {
	r := NewModulePermissionRegistry()
	if err := r.RegisterModule("first", entry("dup_t.view")); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, mod string
		entries   []PermissionEntry
		owner     string
	}{
		{"core key", "second", []PermissionEntry{entry(string(PermContainersView))}, "core"},
		{"seam key", "second", []PermissionEntry{entry(string(PermConfigSyncView))}, "core"},
		{"other module", "second", []PermissionEntry{entry("dup_t.view")}, "first"},
		{"same call", "second", []PermissionEntry{entry("new_t.view"), entry("new_t.view")}, "second"},
	}
	for _, c := range cases {
		err := r.RegisterModule(c.mod, c.entries...)
		var dup *DuplicatePermissionError
		if !errors.As(err, &dup) {
			t.Fatalf("%s: got %v, want *DuplicatePermissionError", c.name, err)
		}
		if dup.Owner != c.owner || dup.Module != c.mod {
			t.Fatalf("%s: got owner %q module %q, want %q %q", c.name, dup.Owner, dup.Module, c.owner, c.mod)
		}
	}
	if r.Owner("new_t.view") != "" {
		t.Fatal("a refused call registered part of its entries")
	}
	if !errors.Is(r.RegisterModule("", entry("x_t.view")), ErrNoModuleName) {
		t.Fatal("a nameless registration was accepted")
	}
}

// TestModulePermissionsJoinTheCatalog checks the host registry feeds CatalogSeed and
// AllPermissions, which every scope lookup and the role editor read.
func TestModulePermissionsJoinTheCatalog(t *testing.T) {
	saved := ModulePermissions
	t.Cleanup(func() { ModulePermissions = saved })
	ModulePermissions = NewModulePermissionRegistry()
	if err := ModulePermissions.RegisterModule("probe", entry("probe_t.view")); err != nil {
		t.Fatal(err)
	}
	inSeed, inAll := false, false
	for _, e := range CatalogSeed() {
		inSeed = inSeed || e.Key == "probe_t.view"
	}
	for _, p := range AllPermissions() {
		inAll = inAll || p == "probe_t.view"
	}
	if !inSeed || !inAll {
		t.Fatalf("module key in CatalogSeed=%v AllPermissions=%v", inSeed, inAll)
	}
}
