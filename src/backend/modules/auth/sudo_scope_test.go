// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

func TestSudoScopeAllowsADataRootMove(t *testing.T) {
	if !allowedSudoScopes[dataroot.SudoScopeMove] {
		t.Fatalf("scope %q must be in the closed sudo scope set, or the move can never open its window", dataroot.SudoScopeMove)
	}
	if allowedSudoScopes["data_root.anything"] {
		t.Fatal("the scope set must stay closed")
	}
}
