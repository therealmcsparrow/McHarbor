// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestSealedClaimDoesNotSpendTheApproval guards the one permitted attempt: executing while sealed is
// refused and the request stays approved for after the unseal.
func TestSealedClaimDoesNotSpendTheApproval(t *testing.T) {
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, allowAll{allowed: map[string]bool{"req": true}})
	f.svc.enc = enc
	f.rule(t, CategoryPluginUninstall, 1)
	ctx := context.Background()
	id := heldID(t, f.do(t, "POST", "/api/appstore/plugins/uninstall", "req", `{"slug":"addon-kvm"}`))
	if _, err := f.svc.Decide(ctx, id, "boss", "boss", DecideInput{Approve: true}, yes); err != nil {
		t.Fatal(err)
	}
	master := enc.KeyMaterial()
	enc.Seal()
	if _, _, err := f.svc.Claim(ctx, id, "req"); !errors.Is(err, encryption.ErrVaultSealed) {
		t.Fatalf("sealed claim = %v, want the sealed refusal", err)
	}
	if err := enc.InstallMaster(master); err != nil {
		t.Fatal(err)
	}
	if _, body, err := f.svc.Claim(ctx, id, "req"); err != nil || len(body) == 0 {
		t.Fatalf("claim after the unseal = %q, %v; the attempt was spent while sealed", body, err)
	}
}
