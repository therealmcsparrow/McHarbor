// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// loadTestRing gives enc a ring with one active data key and one active hmac key, so new vault
// writes are sealed as v2a.
func loadTestRing(t *testing.T, enc *encryption.Service) {
	t.Helper()
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, _, err := enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := enc.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
}

func storedValue(t *testing.T, database *sql.DB, table, id string) string {
	t.Helper()
	var v string
	q := "SELECT value FROM " + table + " WHERE id = ?" // SQL identifier: test constants
	if err := database.QueryRow(q, id).Scan(&v); err != nil {
		t.Fatalf("reading %s %s: %v", table, id, err)
	}
	return v
}

func setStoredValue(t *testing.T, database *sql.DB, id, v string) {
	t.Helper()
	if _, err := database.Exec("UPDATE secrets SET value = ? WHERE id = ?", v, id); err != nil {
		t.Fatalf("overwriting secret %s: %v", id, err)
	}
}

func createGlobal(t *testing.T, svc *Service, name, value string) *Secret {
	t.Helper()
	sec, _, err := svc.Create(context.Background(), "user1", "envAAA", CreateRequest{Name: name, Scope: ScopeGlobal, Value: value})
	if err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	return sec
}

func wantFormat(t *testing.T, v, format string) {
	t.Helper()
	if _, got := encryption.KidOf(v); got != format {
		t.Fatalf("stored value is %q, want %s", got, format)
	}
}

// TestVaultCiphertextCopiedToOtherSecretFails pins the point of the AAD: a value lifted from one
// secret's row into another's must not open there, so row-level write access is not a read.
func TestVaultCiphertextCopiedToOtherSecretFails(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	loadTestRing(t, svc.enc)
	ctx := context.Background()
	a := createGlobal(t, svc, "ALPHA", "alpha-value")
	b := createGlobal(t, svc, "BETA", "beta-value")

	copied := storedValue(t, database, "secrets", a.ID)
	wantFormat(t, copied, "v2a")
	setStoredValue(t, database, b.ID, copied)

	if got, err := svc.Reveal(ctx, b.ID); err == nil {
		t.Fatalf("secret B opened secret A's ciphertext as %q", got)
	}
	if got, err := svc.Reveal(ctx, a.ID); err != nil || got != "alpha-value" {
		t.Fatalf("secret A reveal = %q (%v)", got, err)
	}
	if _, _, _, err := svc.lookup(ctx, "BETA", ResolveScope{}); err == nil {
		t.Fatal("the deploy resolver opened a copied ciphertext")
	}
}

// TestRollbackStillDecrypts checks archived versions keep opening after a rollback moves their
// ciphertext back into the current row, because the AAD names the secret and not the version.
func TestRollbackStillDecrypts(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	loadTestRing(t, svc.enc)
	ctx := context.Background()
	sec := createGlobal(t, svc, "ROLLME", "first")
	for _, v := range []string{"second", "third"} {
		if _, _, err := svc.Rotate(ctx, "user1", "envAAA", sec.ID, RotateRequest{Value: v}); err != nil {
			t.Fatalf("rotating to %s: %v", v, err)
		}
	}
	rows, err := database.Query("SELECT value FROM secret_versions WHERE secret_id = ? LIMIT 1000", sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	var archived []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		archived = append(archived, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	closeRows(rows)
	if len(archived) != 2 {
		t.Fatalf("archived %d versions, want 2", len(archived))
	}
	for _, v := range archived {
		wantFormat(t, v, "v2a")
	}

	if _, err := svc.Rollback(ctx, "user1", "envAAA", sec.ID, 1); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if got, err := svc.Reveal(ctx, sec.ID); err != nil || got != "first" {
		t.Fatalf("after rollback reveal = %q (%v), want first", got, err)
	}
	if _, err := svc.Rollback(ctx, "user1", "envAAA", sec.ID, 3); err != nil {
		t.Fatalf("rolling back the rollback: %v", err)
	}
	if got, err := svc.Reveal(ctx, sec.ID); err != nil || got != "third" {
		t.Fatalf("after second rollback reveal = %q (%v), want third", got, err)
	}
}

// TestAdoptionSealsWithFinalID adopts a credential whose first name is taken, so the insert
// retries; the stored value must be bound to the id the row finally carries.
func TestAdoptionSealsWithFinalID(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	loadTestRing(t, svc.enc)
	ctx := context.Background()
	spec := LegacyCatalog()[0] // webhooks
	createGlobal(t, svc, systemSecretName(spec.NamePrefix, "Deploy notifier", "wh-1"), "squatter")
	seedWebhook(t, svc, database, "wh-1", "Deploy notifier", "sig_abc123")

	if err := svc.AdoptLegacyColumns(ctx, spec); err != nil {
		t.Fatalf("adoption: %v", err)
	}
	pointer := webhookSecretID(t, database, "wh-1")
	if !pointer.Valid || pointer.String == "" {
		t.Fatal("the row was not adopted")
	}
	v := storedValue(t, database, "secrets", pointer.String)
	wantFormat(t, v, "v2a")
	if got, err := svc.enc.DecryptWithAAD(v, "secret:"+pointer.String); err != nil || got != "sig_abc123" {
		t.Fatalf("adopted value opens to %q (%v) under its final id", got, err)
	}
	if got, err := svc.ReadThrough(ctx, pointer, ""); err != nil || got != "sig_abc123" {
		t.Fatalf("read-through = %q (%v)", got, err)
	}
	if err := svc.SetSystemValue(ctx, pointer.String, "sig_rotated"); err != nil {
		t.Fatalf("set system value: %v", err)
	}
	wantFormat(t, storedValue(t, database, "secrets", pointer.String), "v2a")
	if got, err := svc.SystemValue(ctx, pointer.String); err != nil || got != "sig_rotated" {
		t.Fatalf("system value = %q (%v)", got, err)
	}
}

// TestVaultWritesV1BeforeRingAndV2aAfter covers an install that has not switched to the ring yet:
// it keeps writing v1, and once the ring loads new writes are v2a while old v1 values still open.
func TestVaultWritesV1BeforeRingAndV2aAfter(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	sec := createGlobal(t, svc, "SWITCHER", "before")
	wantFormat(t, storedValue(t, database, "secrets", sec.ID), "v1")

	loadTestRing(t, svc.enc)
	if got, err := svc.Reveal(ctx, sec.ID); err != nil || got != "before" {
		t.Fatalf("v1 value after ring load = %q (%v)", got, err)
	}
	if _, _, err := svc.Rotate(ctx, "user1", "envAAA", sec.ID, RotateRequest{Value: "after"}); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	wantFormat(t, storedValue(t, database, "secrets", sec.ID), "v2a")
	if got, err := svc.Reveal(ctx, sec.ID); err != nil || got != "after" {
		t.Fatalf("v2a reveal = %q (%v)", got, err)
	}
	if _, err := svc.Rollback(ctx, "user1", "envAAA", sec.ID, 1); err != nil {
		t.Fatalf("rollback to the v1 version: %v", err)
	}
	if got, err := svc.Reveal(ctx, sec.ID); err != nil || got != "before" {
		t.Fatalf("rolled-back v1 reveal = %q (%v)", got, err)
	}
}

// TestVaultRefusesPastedV2Value checks a v2 value from another column never opens as vault data,
// and that a plaintext which is itself ring ciphertext is refused rather than stored unsealed.
func TestVaultRefusesPastedV2Value(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	loadTestRing(t, svc.enc)
	ctx := context.Background()
	sec := createGlobal(t, svc, "PASTED", "original")

	v2, err := svc.enc.Encrypt("from-another-column")
	if err != nil {
		t.Fatal(err)
	}
	wantFormat(t, v2, "v2")
	setStoredValue(t, database, sec.ID, v2)
	if got, err := svc.Reveal(ctx, sec.ID); !errors.Is(err, encryption.ErrAADRequired) {
		t.Fatalf("pasted v2 reveal = %q (%v), want ErrAADRequired", got, err)
	}

	if _, _, err := svc.Create(ctx, "user1", "envAAA", CreateRequest{Name: "SEALED_INPUT", Scope: ScopeGlobal, Value: v2}); !errors.Is(err, ErrValueSealed) {
		t.Fatalf("creating with a ring-sealed plaintext: %v, want ErrValueSealed", err)
	}
}
