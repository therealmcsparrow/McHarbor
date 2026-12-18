// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ErrValueSealed refuses a vault value that is already ring ciphertext, so a pasted copy of another
// value is never stored as vault data; the handler answers it with its own 400 code.
var ErrValueSealed = errors.New("secret value is already sealed ciphertext")

// VaultAAD is the associated data a vault value is bound to. It names the secret and not the
// version, because rotation, archiving and rollback move ciphertext between versions of one secret.
func VaultAAD(secretID string) string {
	return "secret:" + secretID
}

// SealVaultValue seals plain for the secret secretID (secrets.value or one of its
// secret_versions rows): v2a under the ring, or v1 under the master key while no ring is loaded.
func SealVaultValue(enc *encryption.Service, plain, secretID string) (string, error) {
	if secretID == "" {
		return "", encryption.ErrAADRequired
	}
	if kid, format := encryption.KidOf(plain); kid != "" && (format == "v2" || format == "v2a") {
		return "", ErrValueSealed
	}
	sealed, err := enc.EncryptWithAAD(plain, VaultAAD(secretID))
	if errors.Is(err, encryption.ErrNoRing) {
		// EncryptMaster, not Encrypt: a ring loading between the two calls would make Encrypt
		// write v2, which the vault refuses to open.
		return enc.EncryptMaster(plain)
	}
	if err != nil {
		return "", err
	}
	return sealed, nil
}

// OpenVaultValue opens a stored vault value of the secret secretID: v2a only under that secret's
// AAD, legacy v1 without AAD, and a v2 value (another column's ciphertext) never.
func OpenVaultValue(enc *encryption.Service, ciphertext, secretID string) (string, error) {
	return enc.DecryptWithAAD(ciphertext, VaultAAD(secretID))
}
