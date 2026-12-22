// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package license

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestSealedInstallStaysLicensed guards the licence page and the seat count: the tier is a plain column,
// so a sealed install must not read as unlicensed, while anything that sends the key is refused.
func TestSealedInstallStaysLicensed(t *testing.T) {
	database, svc, _ := pingFixture(t, filepath.Join(t.TempDir(), "sealed.db"))
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	svc.enc = enc
	key, err := enc.Encrypt("MCH-KEY")
	if err != nil {
		t.Fatal(err)
	}
	install, err := enc.Encrypt("instance-1")
	if err != nil {
		t.Fatal(err)
	}
	const now = "2026-12-22T00:00:00Z"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"DELETE FROM license_installs", nil},
		{"INSERT INTO license_installs (id, install_key, key_masked, created_at, updated_at) VALUES ('i', ?, 'inst', ?, ?)", []any{install, now, now}},
		{"INSERT INTO licenses (id, license_key, key_masked, tier, status, valid, active, activated_at, created_at, updated_at) VALUES ('l', ?, 'MCH-****', 'business', 'active', 1, 1, ?, ?, ?)", []any{key, now, now, now}},
	} {
		if _, err := database.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	enc.Seal()
	ctx := context.Background()
	detail, err := svc.Detail(ctx)
	if err != nil || detail.License == nil || detail.License.KeyMasked != "MCH-****" {
		t.Fatalf("sealed licence page = %+v, %v", detail.License, err)
	}
	if err := svc.Deactivate(ctx, "admin"); !errors.Is(err, encryption.ErrVaultSealed) {
		t.Fatalf("deactivate while sealed = %v, want the sealed refusal", err)
	}
	if row, err := svc.activeRow(ctx); err != nil || row == nil {
		t.Fatalf("the refused deactivate dropped the licence: %v, %v", row, err)
	}
}
