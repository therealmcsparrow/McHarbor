// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

// Kind names what opens an envelope; it is bound into the AAD, so a row cannot be relabelled.
type Kind string

// KindPassphrase is opened by a key Argon2id derives from the passphrase.
const KindPassphrase Kind = "passphrase"

// KindShamir is opened by the key a quorum of shares combines to; the shares never split M itself.
const KindShamir Kind = "shamir"

// KindRecovery is opened by the random recovery key shown once at enable.
const KindRecovery Kind = "recovery"

// KindAutoFile is opened by the random key inside one auto-unseal file; revoking it deletes the row.
const KindAutoFile Kind = "auto_file"

// KindPreviousMaster holds the master before sealing, wrapped under a key derived from the current
// master, so v1 values and legacy fingerprints keep opening until the sweep has moved them.
const KindPreviousMaster Kind = "previous_master"

const (
	aadPrefix   = "mcharbor/seal/v1"
	prevKeyInfo = "mcharbor/seal-prev/v1"
	nonceLength = 12
	maxIDLength = 64
)

// ErrEnvelopeOpen means the credential does not open the envelope; it never says why, so the
// refusal is no oracle for which part was wrong.
var ErrEnvelopeOpen = errors.New("unseal: the credential does not open the envelope")

// ErrMalformedEnvelope means a stored envelope or its arguments are structurally invalid.
var ErrMalformedEnvelope = errors.New("unseal: malformed envelope")

// Envelope is one stored wrap of the master key. Salt and KDF are set for KindPassphrase only;
// Wrapped is base64(nonce | AES-256-GCM ciphertext) with AAD "mcharbor/seal/v1|sealId|kind|id",
// plus "|kdf|salt" for a passphrase envelope.
type Envelope struct {
	ID      string
	SealID  string
	Kind    Kind
	KDF     string
	Salt    string
	Wrapped string
}

// RandomKey returns a fresh 32-byte key from crypto/rand: a master, a Shamir quorum key, a
// recovery key or an auto-unseal file key.
func RandomKey() ([]byte, error) {
	k := make([]byte, keyLength)
	if _, err := rand.Read(k); err != nil {
		return nil, fmt.Errorf("unseal: reading random key: %w", err)
	}
	return k, nil
}

func validID(id string) bool {
	if id == "" || len(id) > maxIDLength {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// randomKeyKind reports whether kind is opened directly by a random 32-byte key.
func randomKeyKind(kind Kind) bool {
	return kind == KindShamir || kind == KindRecovery || kind == KindAutoFile
}

// envelopeAAD binds an envelope to its seal, kind and id; a passphrase envelope also binds its KDF
// parameters and salt, so a database writer cannot downgrade the costs of a stored envelope that a
// later operation might re-wrap with "the envelope's own parameters".
func envelopeAAD(env Envelope) []byte {
	aad := aadPrefix + "|" + env.SealID + "|" + string(env.Kind) + "|" + env.ID
	if env.Kind == KindPassphrase {
		aad += "|" + env.KDF + "|" + env.Salt
	}
	return []byte(aad)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("unseal: creating cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// wrap seals master under wrapKey into env (its ids, kind, KDF and salt already set) and returns it
// with Wrapped filled; it checks every argument first.
func wrap(env Envelope, wrapKey, master []byte) (Envelope, error) {
	if !validID(env.SealID) || !validID(env.ID) || len(wrapKey) != keyLength || len(master) != keyLength {
		return Envelope{}, ErrMalformedEnvelope
	}
	aead, err := newGCM(wrapKey)
	if err != nil {
		return Envelope{}, err
	}
	nonce := make([]byte, nonceLength)
	if _, err := rand.Read(nonce); err != nil {
		return Envelope{}, fmt.Errorf("unseal: reading nonce: %w", err)
	}
	sealed := aead.Seal(nonce, nonce, master, envelopeAAD(env))
	env.Wrapped = base64.StdEncoding.EncodeToString(sealed)
	return env, nil
}

// unwrap opens env with wrapKey and returns the 32-byte master; every failure to authenticate is
// ErrEnvelopeOpen, every structural problem ErrMalformedEnvelope.
func unwrap(env Envelope, wrapKey []byte) ([]byte, error) {
	if !validID(env.SealID) || !validID(env.ID) || len(wrapKey) != keyLength {
		return nil, ErrMalformedEnvelope
	}
	data, err := base64.StdEncoding.DecodeString(env.Wrapped)
	if err != nil || len(data) < nonceLength {
		return nil, ErrMalformedEnvelope
	}
	aead, err := newGCM(wrapKey)
	if err != nil {
		return nil, err
	}
	master, err := aead.Open(nil, data[:nonceLength], data[nonceLength:], envelopeAAD(env))
	if err != nil {
		return nil, ErrEnvelopeOpen
	}
	if len(master) != keyLength {
		clear(master)
		return nil, ErrMalformedEnvelope
	}
	return master, nil
}

// SealEnvelope wraps master under a random credential key (KindShamir, KindRecovery or
// KindAutoFile); passphrase and previous-master envelopes have their own constructors.
func SealEnvelope(sealID, id string, kind Kind, key, master []byte) (Envelope, error) {
	if !randomKeyKind(kind) {
		return Envelope{}, ErrMalformedEnvelope
	}
	return wrap(Envelope{ID: id, SealID: sealID, Kind: kind}, key, master)
}

// OpenEnvelope opens a KindShamir, KindRecovery or KindAutoFile envelope with its credential key.
func OpenEnvelope(env Envelope, key []byte) ([]byte, error) {
	if !randomKeyKind(env.Kind) {
		return nil, ErrMalformedEnvelope
	}
	return unwrap(env, key)
}

// NewPassphraseEnvelope wraps master under Argon2id(passphrase) with DefaultKDF and a fresh salt.
func NewPassphraseEnvelope(sealID, id, passphrase string, master []byte) (Envelope, error) {
	return newPassphraseEnvelope(sealID, id, passphrase, master, DefaultKDF)
}

func newPassphraseEnvelope(sealID, id, passphrase string, master []byte, p KDFParams) (Envelope, error) {
	if !p.valid() {
		return Envelope{}, ErrBadKDFParams
	}
	pass, err := NormalizePassphrase(passphrase, true)
	if err != nil {
		return Envelope{}, err
	}
	defer clear(pass)
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return Envelope{}, fmt.Errorf("unseal: reading salt: %w", err)
	}
	key := deriveKey(pass, salt, p)
	defer clear(key)
	return wrap(Envelope{
		ID: id, SealID: sealID, Kind: KindPassphrase,
		KDF: p.String(), Salt: base64.StdEncoding.EncodeToString(salt),
	}, key, master)
}

// OpenPassphraseEnvelope derives the key with the envelope's own stored parameters and opens it.
func OpenPassphraseEnvelope(env Envelope, passphrase string) ([]byte, error) {
	if env.Kind != KindPassphrase {
		return nil, ErrMalformedEnvelope
	}
	p, err := ParseKDF(env.KDF)
	if err != nil {
		return nil, err
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil || len(salt) != saltLength {
		return nil, ErrMalformedEnvelope
	}
	pass, err := NormalizePassphrase(passphrase, false)
	if err != nil {
		return nil, err
	}
	defer clear(pass)
	key := deriveKey(pass, salt, p)
	defer clear(key)
	return unwrap(env, key)
}

// previousKey derives the key that wraps the previous master from the current one.
func previousKey(master []byte) ([]byte, error) {
	if len(master) != keyLength {
		return nil, ErrMalformedEnvelope
	}
	k, err := hkdf.Key(sha256.New, master, nil, prevKeyInfo, keyLength)
	if err != nil {
		return nil, fmt.Errorf("unseal: deriving previous-master key: %w", err)
	}
	return k, nil
}

// SealPreviousMaster wraps previous under a key derived from master (HKDF "mcharbor/seal-prev/v1").
func SealPreviousMaster(sealID, id string, master, previous []byte) (Envelope, error) {
	k, err := previousKey(master)
	if err != nil {
		return Envelope{}, err
	}
	defer clear(k)
	return wrap(Envelope{ID: id, SealID: sealID, Kind: KindPreviousMaster}, k, previous)
}

// OpenPreviousMaster opens a KindPreviousMaster envelope with the current master.
func OpenPreviousMaster(env Envelope, master []byte) ([]byte, error) {
	if env.Kind != KindPreviousMaster {
		return nil, ErrMalformedEnvelope
	}
	k, err := previousKey(master)
	if err != nil {
		return nil, err
	}
	defer clear(k)
	return unwrap(env, k)
}
