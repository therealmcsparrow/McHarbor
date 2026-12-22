// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package encryption seals sensitive columns with AES-256-GCM so they are never stored in plaintext.
package encryption

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	keyLength = 32 // AES-256
	ivLength  = 12 // GCM nonce
	prefix    = "enc:v1:"
	prefixV2  = "enc:v2:"
	prefixV2A = "enc:v2a:"
)

var (
	randRead     = rand.Read
	readFile     = os.ReadFile
	mkdirAll     = os.MkdirAll
	writeFile    = writeNewFile
	newAESCipher = aes.NewCipher
	newGCM       = cipher.NewGCM
)

// Service handles AES-256-GCM encryption compatible with the TS version. Until LoadRing installs a
// key ring it seals v1 values with the raw master key; afterwards it seals v2 with the active data key.
// Without a master installed (NewSealed, Seal) it is sealed and refuses with ErrVaultSealed.
type Service struct {
	// mu serialises writers of st and guards reloader; readers of st never lock.
	mu sync.RWMutex
	st atomic.Pointer[masterState]
	// sealedHashKey keys StableHash while sealed: random per Service, so it matches no stored digest.
	// It is seeded once on first use, so even a zero-value Service never hashes with a nil key.
	sealedOnce    sync.Once
	sealedHashKey []byte
	// reloader refreshes the ring from storage; this package has no database, so the owner installs it.
	reloader func(ctx context.Context) error
	// reloadNow is reloader for Decrypt, which has no context to pass on.
	reloadNow func() error
	// missMu guards missLast, the last LoadRingAfterMiss read; missClock is a test seam (nil = time.Now).
	missMu    sync.Mutex
	missLast  time.Time
	missClock func() time.Time
}

// New creates an unsealed encryption service from the configured master key, generating
// DATA_DIR/.encryption_key when none is configured.
func New(dataDir, envKey string) (*Service, error) {
	key, _, err := LoadMaster(dataDir, envKey)
	if err != nil {
		return nil, err
	}
	if key == nil {
		if key, err = GenerateKeyFile(dataDir); err != nil {
			return nil, err
		}
	}
	defer clear(key)
	s := NewSealed()
	if err := s.InstallMaster(key); err != nil {
		return nil, err
	}
	return s, nil
}

// Encrypt seals plaintext as v2 under the active data key, or as v1 with the master key while no
// ring is loaded, so callers work the same before and after the ring is booted. Sealed-looking input
// is sealed like any text: storing it verbatim would let a pasted ciphertext open as another value.
func (s *Service) Encrypt(plaintext string) (string, error) {
	st := s.state()
	if st == nil {
		return "", ErrVaultSealed
	}
	if st.ring == nil {
		return encryptV1(st, plaintext)
	}
	sealed, err := seal(st.ring.data[st.ring.activeData], []byte(plaintext), nil)
	if err != nil {
		return "", err
	}
	return prefixV2 + st.ring.activeData + ":" + sealed, nil
}

// EncryptMaster seals plaintext as v1 with the raw master key even when a ring is loaded; it is for
// values read before the database opens (database.json), when no ring can be loaded to open v2.
func (s *Service) EncryptMaster(plaintext string) (string, error) {
	st := s.state()
	if st == nil {
		return "", ErrVaultSealed
	}
	return encryptV1(st, plaintext)
}

func encryptV1(st *masterState, plaintext string) (string, error) {
	sealed, err := seal(st.m.gcm, []byte(plaintext), nil)
	if err != nil {
		return "", err
	}
	return prefix + sealed, nil
}

// Decrypt opens v1 and v2 values and returns an unprefixed value as-is; a v2a value is refused
// with ErrAADRequired, because opening vault data needs the AAD it was bound to.
func (s *Service) Decrypt(encrypted string) (string, error) {
	switch {
	case strings.HasPrefix(encrypted, prefixV2A):
		return "", ErrAADRequired
	case strings.HasPrefix(encrypted, prefixV2):
		return s.openV2(strings.TrimPrefix(encrypted, prefixV2), nil)
	case strings.HasPrefix(encrypted, prefix):
		return s.openV1(strings.TrimPrefix(encrypted, prefix))
	default:
		return encrypted, nil // not encrypted
	}
}

// openV1 opens a v1 body with the raw current master and, after a master change, the previous one;
// the current master's error is the one returned, so a value neither opens reads as before.
func (s *Service) openV1(body string) (string, error) {
	st := s.state()
	if st == nil {
		return "", ErrVaultSealed
	}
	plaintext, err := open(st.m.gcm, body, nil)
	if err != nil {
		if prev, ok := openV1Previous(st, body); ok {
			return string(prev), nil
		}
		return "", err
	}
	return string(plaintext), nil
}

// StableHash returns a keyed, deterministic digest for indexing sensitive values; once a ring is
// loaded it uses the ring's HMAC key, so a master key change never alters fingerprints. While sealed
// it keys with a random per-process key, so a lookup misses instead of matching; a caller that
// stores the digest uses StableHashChecked.
func (s *Service) StableHash(value string) string {
	st := s.state()
	switch {
	case st == nil:
		return hmacHex(s.sealedKey(), value)
	case st.ring != nil:
		return hmacHex(st.ring.hmacKey, value)
	default:
		return hmacHex(st.m.hashKey, value)
	}
}

// LegacyStableHash returns the digest StableHash produced before the key ring, keyed by the raw
// master key, so fingerprints stored by older builds can still be looked up and re-fingerprinted.
func (s *Service) LegacyStableHash(value string) string {
	st := s.state()
	if st == nil {
		return hmacHex(s.sealedKey(), value)
	}
	return hmacHex(st.m.hashKey, value)
}

func hmacHex(key []byte, value string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

// seal encrypts plain with a fresh random nonce and returns base64(nonce|ciphertext).
func seal(aead cipher.AEAD, plain, aad []byte) (string, error) {
	nonce := make([]byte, ivLength)
	if _, err := randRead(nonce); err != nil {
		return "", fmt.Errorf("generating nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, aad)), nil
}

// open reverses seal; the error never carries the ciphertext or the plaintext.
func open(aead cipher.AEAD, body string, aad []byte) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, fmt.Errorf("decoding ciphertext: %w", err)
	}
	if len(data) < ivLength {
		return nil, fmt.Errorf("ciphertext too short")
	}
	plaintext, err := aead.Open(nil, data[:ivLength], data[ivLength:], aad)
	if err != nil {
		return nil, fmt.Errorf("decrypting: %w", err)
	}
	return plaintext, nil
}

// KeyMaterial returns a copy of the master key. Only the instance export needs it:
// v1 values and the wrapped ring keys restored without it decrypt to nothing. It is nil while sealed.
func (s *Service) KeyMaterial() []byte {
	st := s.state()
	if st == nil {
		return nil
	}
	return append([]byte(nil), st.m.hashKey...)
}

// IsEncrypted reports whether value carries any sealed format (v1, v2 or v2a), so backfills and
// restores never seal a value twice or treat ciphertext as plaintext.
func IsEncrypted(value string) bool {
	return strings.HasPrefix(value, prefix) || strings.HasPrefix(value, prefixV2) || strings.HasPrefix(value, prefixV2A)
}

// IsRingSealed reports whether v is a well-formed v2 or v2a value (prefix and a kid). Host sealing
// re-seals such input; only the plugin adapter leaves it alone, for older plugin backfills.
func IsRingSealed(v string) bool {
	kid, format := KidOf(v)
	return kid != "" && (format == "v2" || format == "v2a")
}
