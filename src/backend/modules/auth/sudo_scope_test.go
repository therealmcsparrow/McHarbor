// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"testing"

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

// TestSudoScopeAllowsSealManage guards the seal routes: without the scope no step-up window for
// seal.manage can be opened, so every seal change would refuse.
func TestSudoScopeAllowsSealManage(t *testing.T) {
	if !allowedSudoScopes[unseal.SudoScopeManage] {
		t.Fatalf("scope %q must be in the closed sudo scope set", unseal.SudoScopeManage)
	}
}
