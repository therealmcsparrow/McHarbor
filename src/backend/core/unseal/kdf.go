// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

// MinPassphraseRunes is the shortest passphrase a new envelope accepts; there are no composition
// rules, length is what resists the offline attack on a copied database.
const MinPassphraseRunes = 15

// MaxPassphraseBytes caps a passphrase after NFC normalisation, so the KDF input stays bounded.
const MaxPassphraseBytes = 1024

// maxRawPassphraseBytes caps the input before normalisation, which can grow a string.
const maxRawPassphraseBytes = 4 * MaxPassphraseBytes

const (
	saltLength = 16
	keyLength  = 32
)

// KDF parameter caps: a stored envelope is untrusted input, so a database writer must not be able
// to make one unseal attempt cost unbounded time or memory.
const (
	maxKDFTime      = 16
	maxKDFMemoryKiB = 1 << 20
	maxKDFThreads   = 16
)

// ErrPassphraseTooShort refuses a new passphrase under MinPassphraseRunes runes.
var ErrPassphraseTooShort = errors.New("unseal: passphrase is too short")

// ErrPassphraseTooLong refuses a passphrase over MaxPassphraseBytes after normalisation.
var ErrPassphraseTooLong = errors.New("unseal: passphrase is too long")

// ErrPassphraseInvalid refuses a passphrase that is not valid UTF-8, which has no NFC form.
var ErrPassphraseInvalid = errors.New("unseal: passphrase is not valid UTF-8")

// ErrBadKDFParams refuses stored KDF parameters that do not parse or exceed the caps.
var ErrBadKDFParams = errors.New("unseal: invalid key derivation parameters")

// KDFParams are the Argon2id costs one passphrase envelope was made with; they are stored per
// envelope so a later release can raise them without breaking older envelopes.
type KDFParams struct {
	Time      uint32
	MemoryKiB uint32
	Threads   uint8
}

// DefaultKDF is t=4, 128 MiB, p=4: stronger than the instance export's, because this envelope sits
// in every copy of the database.
var DefaultKDF = KDFParams{Time: 4, MemoryKiB: 128 * 1024, Threads: 4}

// String encodes p for the envelope row, e.g. "argon2id$v=19$t=4,m=131072,p=4".
func (p KDFParams) String() string {
	return fmt.Sprintf("argon2id$v=%d$t=%d,m=%d,p=%d", argon2.Version, p.Time, p.MemoryKiB, p.Threads)
}

func (p KDFParams) valid() bool {
	return p.Time >= 1 && p.Time <= maxKDFTime &&
		p.Threads >= 1 && p.Threads <= maxKDFThreads &&
		p.MemoryKiB >= 8*uint32(p.Threads) && p.MemoryKiB <= maxKDFMemoryKiB
}

// ParseKDF reads a String form back and refuses anything non-canonical or over the caps.
func ParseKDF(s string) (KDFParams, error) {
	var version int
	var p KDFParams
	n, err := fmt.Sscanf(s, "argon2id$v=%d$t=%d,m=%d,p=%d", &version, &p.Time, &p.MemoryKiB, &p.Threads)
	if err != nil || n != 4 || version != argon2.Version || !p.valid() || p.String() != s {
		return KDFParams{}, ErrBadKDFParams
	}
	return p, nil
}

// NormalizePassphrase returns the NFC form of p as bytes, so a passphrase typed with composed or
// decomposed characters derives the same key. forNew enforces the minimum length; opening does
// not, so raising the minimum never locks out an existing envelope.
func NormalizePassphrase(p string, forNew bool) ([]byte, error) {
	if len(p) > maxRawPassphraseBytes {
		return nil, ErrPassphraseTooLong
	}
	if !utf8.ValidString(p) {
		return nil, ErrPassphraseInvalid
	}
	n := norm.NFC.String(p)
	if len(n) > MaxPassphraseBytes {
		return nil, ErrPassphraseTooLong
	}
	if forNew && utf8.RuneCountInString(n) < MinPassphraseRunes {
		return nil, ErrPassphraseTooShort
	}
	return []byte(n), nil
}

// deriveKey runs Argon2id; the caller has validated p and owns clearing the result.
func deriveKey(pass, salt []byte, p KDFParams) []byte {
	return argon2.IDKey(pass, salt, p.Time, p.MemoryKiB, p.Threads, keyLength)
}
