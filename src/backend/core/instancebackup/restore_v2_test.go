// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestVaultAADMatchesSecrets keeps the restore's copy of the vault AAD equal to the vault's own.
func TestVaultAADMatchesSecrets(t *testing.T) {
	if vaultAAD("s1") != secrets.VaultAAD("s1") {
		t.Fatalf("vaultAAD %q != secrets.VaultAAD %q", vaultAAD("s1"), secrets.VaultAAD("s1"))
	}
}

func ringService(t *testing.T, key []byte) (*encryption.Service, []encryption.WrappedKey) {
	t.Helper()
	enc, err := encryption.New("", base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}
	var ring []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := enc.WrapNewKey(kind)
		clear(raw)
		if err != nil {
			t.Fatal(err)
		}
		ring = append(ring, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := enc.LoadRing(ring); err != nil {
		t.Fatal(err)
	}
	return enc, ring
}

// TestReencrypterRefusesMisplacedRingValues: a vault value outside the vault and a non-vault
// value in a vault row are refused rather than laundered into the other kind.
func TestReencrypterRefusesMisplacedRingValues(t *testing.T) {
	fromKey, toKey := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	src, srcRing := ringService(t, fromKey)
	_, dstRing := ringService(t, toKey)
	r, err := newReencrypter(fromKey, nil, srcRing, toKey, dstRing)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := src.Encrypt("plain")
	if err != nil {
		t.Fatal(err)
	}
	v2a, err := src.EncryptWithAAD("vault", vaultAAD("s1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.cell(v2a); !errors.Is(err, errVaultOutsideVault) {
		t.Fatalf("a v2a value outside the vault: %v", err)
	}
	if _, err := r.vault(v2, "s1"); !errors.Is(err, errUndecryptable) || !errors.Is(err, encryption.ErrAADRequired) {
		t.Fatalf("a v2 value in a vault row: %v", err)
	}
	if _, err := r.vault(v2a, "s2"); !errors.Is(err, errUndecryptable) {
		t.Fatalf("a vault value moved to another secret opened: %v", err)
	}
	if _, err := r.vault(v2a, ""); !errors.Is(err, errMissingSecretID) {
		t.Fatalf("a vault row without a secret id: %v", err)
	}
	if _, err := r.cell("enc:v2:"); !errors.Is(err, errMalformedValue) {
		t.Fatalf("a malformed value: %v", err)
	}
	if reason := undecryptableReason(errVaultOutsideVault); strings.Contains(reason, errUndecryptable.Error()) || reason == "" {
		t.Fatalf("reason %q", reason)
	}
}

// TestReencrypterConvertsEmbeddedRingValues: a ring value inside plugin text moves to the
// target's key; prose that only spells the v1 prefix is left alone.
func TestReencrypterConvertsEmbeddedRingValues(t *testing.T) {
	fromKey, toKey := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	src, srcRing := ringService(t, fromKey)
	dst, dstRing := ringService(t, toKey)
	r, err := newReencrypter(fromKey, nil, srcRing, toKey, dstRing)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := src.Encrypt("inner")
	if err != nil {
		t.Fatal(err)
	}
	cell := `[{"token":"` + v2 + `"}] and enc:v1:notbase64here`
	out, err := r.cell(cell)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, v2) || !strings.HasSuffix(out, "enc:v1:notbase64here") {
		t.Fatalf("embedded conversion: %q", out)
	}
	tok := sealedToken.FindString(out)
	if got, err := dst.Decrypt(tok); err != nil || got != "inner" {
		t.Fatalf("the converted value does not open on the target: %q %v", got, err)
	}
}
