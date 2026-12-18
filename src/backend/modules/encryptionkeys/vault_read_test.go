// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"testing"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestVaultReadsSweptV2aValue pins the AAD agreement between the sweep and the vault: a legacy v1
// value the sweep reseals as v2a must open through the vault's own read paths.
func TestVaultReadsSweptV2aValue(t *testing.T) {
	e := newRekeyEnv(t)
	id, ver := xid.New().String(), xid.New().String()
	current, err := e.enc.EncryptMaster("swept-current")
	if err != nil {
		t.Fatal(err)
	}
	archived, err := e.enc.EncryptMaster("swept-archived")
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO secrets (id, name, scope, scope_key, value, created_at, updated_at) VALUES (?, ?, 'global', ?, ?, ?, ?)`,
		id, "SWEPT", "global:"+id, current, "2026-12-17T00:00:00Z", "2026-12-17T00:00:00Z")
	e.exec(`INSERT INTO secret_versions (id, secret_id, version, value) VALUES (?, ?, 1, ?)`, ver, id, archived)

	if _, err := e.w.StartRun(context.Background(), ReasonManual); err != nil {
		t.Fatal(err)
	}
	e.tick()

	stored := e.cell("secrets", "value", id)
	if _, format := encryption.KidOf(stored); format != "v2a" {
		t.Fatalf("the sweep left the vault value as %q, want v2a", format)
	}
	svc := secrets.NewService(e.db, e.enc, nil)
	if got, err := svc.Reveal(context.Background(), id); err != nil || got != "swept-current" {
		t.Fatalf("vault reveal of a swept value = %q (%v)", got, err)
	}
	if got, err := svc.SystemValue(context.Background(), id); err != nil || got != "swept-current" {
		t.Fatalf("vault read-through of a swept value = %q (%v)", got, err)
	}
	if got, err := secrets.OpenVaultValue(e.enc, e.cell("secret_versions", "value", ver), id); err != nil || got != "swept-archived" {
		t.Fatalf("swept version opens to %q (%v)", got, err)
	}
}
