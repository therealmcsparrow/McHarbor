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
	"path/filepath"
	"strings"
	"sync"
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
	writeFile    = os.WriteFile
	newAESCipher = aes.NewCipher
	newGCM       = cipher.NewGCM
)

// Service handles AES-256-GCM encryption compatible with the TS version. Until LoadRing installs a
// key ring it seals v1 values with the raw master key; afterwards it seals v2 with the active data key.
type Service struct {
	mu      sync.RWMutex
	gcm     cipher.AEAD
	hashKey []byte
	kek     cipher.AEAD
	ring    *keyRing
	// previous is the master key before a configured master change; nil when none is set.
	previous *previousMaster
	// reloader refreshes the ring from storage; this package has no database, so the owner installs it.
	reloader func(ctx context.Context) error
	// missMu guards missLast, the last LoadRingAfterMiss read; missClock is a test seam (nil = time.Now).
	missMu    sync.Mutex
	missLast  time.Time
	missClock func() time.Time
}

// New creates a new encryption service, loading or generating the key.
func New(dataDir, envKey string) (*Service, error) {
	s := &Service{}

	var keyBytes []byte
	var err error

	if envKey != "" {
		keyBytes, err = base64.StdEncoding.DecodeString(envKey)
		if err != nil {
			return nil, fmt.Errorf("decoding ENCRYPTION_KEY: %w", err)
		}
	} else {
		keyPath := filepath.Join(dataDir, ".encryption_key")
		keyBytes, err = loadOrGenerateKey(keyPath)
		if err != nil {
			return nil, err
		}
	}

	if len(keyBytes) != keyLength {
		return nil, fmt.Errorf("encryption key must be %d bytes, got %d", keyLength, len(keyBytes))
	}
	s.hashKey = append([]byte(nil), keyBytes...)

	block, err := newAESCipher(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("creating AES cipher: %w", err)
	}

	s.gcm, err = newGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating GCM: %w", err)
	}

	s.kek, err = deriveKEK(keyBytes)
	if err != nil {
		return nil, err
	}

	return s, nil
}

// Encrypt seals plaintext as v2 under the active data key, or as v1 with the master key while no
// ring is loaded, so callers work the same before and after the ring is booted. Sealed-looking input
// is sealed like any text: storing it verbatim would let a pasted ciphertext open as another value.
func (s *Service) Encrypt(plaintext string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.ring == nil {
		return s.EncryptMaster(plaintext)
	}
	sealed, err := seal(s.ring.data[s.ring.activeData], []byte(plaintext), nil)
	if err != nil {
		return "", err
	}
	return prefixV2 + s.ring.activeData + ":" + sealed, nil
}

// EncryptMaster seals plaintext as v1 with the raw master key even when a ring is loaded; it is for
// values read before the database opens (database.json), when no ring can be loaded to open v2.
func (s *Service) EncryptMaster(plaintext string) (string, error) {
	sealed, err := seal(s.gcm, []byte(plaintext), nil)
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
	plaintext, err := open(s.gcm, body, nil)
	if err != nil {
		if prev, ok := s.openV1Previous(body); ok {
			return string(prev), nil
		}
		return "", err
	}
	return string(plaintext), nil
}

// StableHash returns a keyed, deterministic digest for indexing sensitive values; once a ring is
// loaded it uses the ring's HMAC key, so a master key change never alters fingerprints.
func (s *Service) StableHash(value string) string {
	s.mu.RLock()
	key := s.hashKey
	if s.ring != nil {
		key = s.ring.hmacKey
	}
	s.mu.RUnlock()
	return hmacHex(key, value)
}

// LegacyStableHash returns the digest StableHash produced before the key ring, keyed by the raw
// master key, so fingerprints stored by older builds can still be looked up and re-fingerprinted.
func (s *Service) LegacyStableHash(value string) string {
	return hmacHex(s.hashKey, value)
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
// v1 values and the wrapped ring keys restored without it decrypt to nothing.
func (s *Service) KeyMaterial() []byte {
	return append([]byte(nil), s.hashKey...)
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

func loadOrGenerateKey(keyPath string) ([]byte, error) {
	if data, err := readFile(keyPath); err == nil {
		return data, nil
	}

	// Generate new key
	key := make([]byte, keyLength)
	if _, err := randRead(key); err != nil {
		return nil, fmt.Errorf("generating encryption key: %w", err)
	}

	dir := filepath.Dir(keyPath)
	if err := mkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating key directory: %w", err)
	}

	if err := writeFile(keyPath, key, 0o600); err != nil {
		return nil, fmt.Errorf("writing encryption key: %w", err)
	}

	return key, nil
}
