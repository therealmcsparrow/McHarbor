// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package atrest

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ringEncryption returns a service with a loaded key ring, so Encrypt writes v2.
func ringEncryption(t *testing.T) *encryption.Service {
	t.Helper()
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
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
	return enc
}

// TestBackfillSkipsV2 guards the boot backfill against sealing a v2 or v2a value a second
// time: the pending query must not even select them, and the stored value stays byte for byte.
func TestBackfillSkipsV2(t *testing.T) {
	database := migratedDB(t)
	enc := ringEncryption(t)
	col := Columns[0]
	v2, err := enc.Encrypt("secret")
	if err != nil {
		t.Fatal(err)
	}
	if kid, format := encryption.KidOf(v2); kid == "" || format != "v2" {
		t.Fatalf("fixture is not v2: %q", v2)
	}
	v2a, err := enc.EncryptWithAAD("secret", "secret:abc")
	if err != nil {
		t.Fatal(err)
	}
	extra := fixtureExtra(col, "plain")
	insertFixture(t, database, col, "v2", v2, extra)
	extra = fixtureExtra(col, "sealed")
	insertFixture(t, database, col, "v2a", v2a, extra)

	page, err := pendingPage(context.Background(), database, col, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 0 {
		t.Fatalf("pendingPage selected %d sealed rows, want none", len(page))
	}
	if _, err := Backfill(context.Background(), database, enc, []Column{col}); err != nil {
		t.Fatal(err)
	}
	if got := readValue(t, database, col, "v2"); got.String != v2 {
		t.Fatalf("v2 value rewritten: %q", got.String)
	}
	if got := readValue(t, database, col, "v2a"); got.String != v2a {
		t.Fatalf("v2a value rewritten: %q", got.String)
	}
}

// TestBackfillSealsVaultRowsBoundToSecret: a plaintext vault value is sealed as v2a bound to
// its secret (a version to its secret_id), because the vault read path refuses a plain v2 value.
func TestBackfillSealsVaultRowsBoundToSecret(t *testing.T) {
	database := migratedDB(t)
	enc := ringEncryption(t)
	var vault []Column
	for _, c := range Columns {
		if c.Table == "secrets" || c.Table == "secret_versions" {
			vault = append(vault, c)
		}
	}
	if len(vault) != 2 {
		t.Fatalf("found %d vault columns, want 2", len(vault))
	}
	insertFixture(t, database, vault[0], "sec1", "current", nil)
	insertFixture(t, database, vault[1], "ver1", "archived", map[string]any{"secret_id": "sec1"})

	if _, err := Backfill(context.Background(), database, enc, vault); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		col       Column
		id, plain string
	}{{vault[0], "sec1", "current"}, {vault[1], "ver1", "archived"}} {
		got := readValue(t, database, c.col, c.id).String
		if _, format := encryption.KidOf(got); format != "v2a" {
			t.Errorf("%s: sealed as %q, want v2a", c.col.Table, format)
			continue
		}
		if opened, err := enc.DecryptWithAAD(got, "secret:sec1"); err != nil || opened != c.plain {
			t.Errorf("%s: opens to %q (%v), want %q", c.col.Table, opened, err, c.plain)
		}
		if _, err := enc.DecryptWithAAD(got, "secret:other"); err == nil {
			t.Errorf("%s: opened for another secret", c.col.Table)
		}
	}
}
