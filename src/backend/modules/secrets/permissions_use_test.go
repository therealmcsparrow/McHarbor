// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestSecretsUseIsRegisteredByTheModule pins secrets.use as a module-owned key with an
// environment scope, because core/secrets gates a vault link on it and a key missing from the
// catalog has no scope.
func TestSecretsUseIsRegisteredByTheModule(t *testing.T) {
	if PermSecretsUse != "secrets.use" {
		t.Fatalf("PermSecretsUse = %q, want secrets.use", PermSecretsUse)
	}
	if owner := rbac.ModulePermissions.Owner(PermSecretsUse); owner != "secrets" {
		t.Fatalf("secrets.use owner = %q, want secrets", owner)
	}
	if !slices.Contains(rbac.AllPermissions(), PermSecretsUse) {
		t.Fatal("secrets.use is not in AllPermissions()")
	}
	var found bool
	for _, e := range rbac.CatalogSeed() {
		if e.Key != PermSecretsUse {
			continue
		}
		found = true
		if e.Scope != "environment" {
			t.Errorf("secrets.use scope = %q, want environment", e.Scope)
		}
		if e.Category != "secrets" || e.Action != "use" {
			t.Errorf("secrets.use category/action = %q/%q, want secrets/use", e.Category, e.Action)
		}
	}
	if !found {
		t.Fatal("secrets.use has no CatalogSeed entry")
	}
}
