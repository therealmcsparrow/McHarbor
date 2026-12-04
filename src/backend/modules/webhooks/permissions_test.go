// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package webhooks

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestWebhookKeysAreOwnedByTheModule checks the keys moved out of core keep their exact
// strings and scope, and reach the catalog the role editor and the scope lookups read.
func TestWebhookKeysAreOwnedByTheModule(t *testing.T) {
	want := map[rbac.Permission]string{
		"webhooks.view": "global", "webhooks.manage": "global", "webhooks.delete": "global",
	}
	seed := map[rbac.Permission]string{}
	for _, e := range rbac.CatalogSeed() {
		seed[e.Key] = e.Scope
	}
	for key, scope := range want {
		if rbac.ModulePermissions.Owner(key) != "webhooks" {
			t.Errorf("%s is not owned by the webhooks module", key)
		}
		if seed[key] != scope {
			t.Errorf("%s has scope %q in the catalog, want %q", key, seed[key], scope)
		}
	}
}
