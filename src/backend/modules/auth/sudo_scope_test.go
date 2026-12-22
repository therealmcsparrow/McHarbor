// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"testing"

	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	"github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

func TestSudoScopeAllowsADataRootMove(t *testing.T) {
	if !allowedSudoScopes[dataroot.SudoScopeMove] {
		t.Fatalf("scope %q must be in the closed sudo scope set, or the move can never open its window", dataroot.SudoScopeMove)
	}
	if allowedSudoScopes["data_root.anything"] {
		t.Fatal("the scope set must stay closed")
	}
}

// TestSudoScopeAllowsAnAPIKeyEdit guards the key edit's step-up: without the scope in the closed
// set the edit dialog could never open the window PATCH /api/api-keys/{id} checks.
func TestSudoScopeAllowsAnAPIKeyEdit(t *testing.T) {
	if !allowedSudoScopes[apikeysc.SudoScopeEdit] {
		t.Fatalf("scope %q must be in the closed sudo scope set", apikeysc.SudoScopeEdit)
	}
}

// TestSudoScopeAllowsSealManage guards the seal routes: without the scope no step-up window for
// seal.manage can be opened, so every seal change would refuse.
func TestSudoScopeAllowsSealManage(t *testing.T) {
	if !allowedSudoScopes[unseal.SudoScopeManage] {
		t.Fatalf("scope %q must be in the closed sudo scope set", unseal.SudoScopeManage)
	}
}
