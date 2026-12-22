// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// ErrVaultSealed means the master key is not installed, so nothing sealed can be opened or written;
// it is named apart from secrets.ErrValueSealed and IsRingSealed, which describe values, not the vault.
var ErrVaultSealed error = vaultSealedError{}

// CodeVaultSealed is the message code of a sealed refusal; core/unseal registers its translations.
const CodeVaultSealed = "err.seal.vault_sealed"

// vaultSealedError is a response.Refusal, so any handler that passes it on answers 503 with the seal's
// own code instead of its generic failure.
type vaultSealedError struct{}

func (vaultSealedError) Error() string { return "encryption: the vault is sealed" }

// HTTPRefusal is the answer of every route that needed a secret while the vault is sealed.
func (vaultSealedError) HTTPRefusal() (status int, code string, retryAfter int) {
	return 503, CodeVaultSealed, 30
}

// ErrMasterChanged means the master key was replaced or removed while a ring or previous master was
// being prepared under the old one, so the result is dropped rather than installed under the wrong key.
var ErrMasterChanged = errors.New("encryption: the master key changed during the operation")

// keyFileName is the generated master key file under the data dir.
const keyFileName = ".encryption_key"

// MasterSource says where LoadMaster found the master key, so the unseal boot can tell an operator
// which configured material to remove once the vault is sealed.
type MasterSource string

// MasterSourceNone means no master key is configured: neither ENCRYPTION_KEY(_FILE) nor a key file.
const MasterSourceNone MasterSource = ""

// MasterSourceEnv means the key came from outside DATA_DIR: a secret file or a variable (config resolves
// them all into one value), which McHarbor cannot remove itself.
const MasterSourceEnv MasterSource = "env"

// MasterSourceDataDir means the key came from DATA_DIR/.encryption_key, which McHarbor generated.
const MasterSourceDataDir MasterSource = "data_dir"

// masterKeys is everything derived from one master key; it is never mutated after it is built.
type masterKeys struct {
	gcm     cipher.AEAD
	kek     cipher.AEAD
	hashKey []byte
}

// masterState is the immutable unsealed state; writers build a new one under Service.mu and swap
// the pointer, so readers never take a lock and never see a half-installed master.
type masterState struct {
	m        *masterKeys
	ring     *keyRing
	previous *previousMaster
}

// state returns the installed master state, or nil while the vault is sealed.
func (s *Service) state() *masterState {
	return s.st.Load()
}

// NewSealed returns a Service with no master installed: every operation that needs a key refuses with
// ErrVaultSealed until InstallMaster runs, and StableHash keys with a random per-process key.
func NewSealed() *Service {
	s := &Service{}
	s.sealedKey()
	return s
}

// sealedKey returns the per-Service random key StableHash uses while sealed, seeding it on first use.
func (s *Service) sealedKey() []byte {
	s.sealedOnce.Do(func() {
		k := make([]byte, keyLength)
		// crypto/rand.Read never returns an error since Go 1.24; it crashes the program instead.
		rand.Read(k) //nolint:errcheck,gosec // see above: the error is always nil
		s.sealedHashKey = k
	})
	return s.sealedHashKey
}

// InstallMaster derives the cipher, KEK and legacy hash key from key and makes the Service unsealed;
// a ring or previous master already loaded stays, since a master change re-wraps the same data keys.
func (s *Service) InstallMaster(key []byte) error {
	m, err := newMasterKeys(key)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := &masterState{m: m}
	if cur := s.st.Load(); cur != nil {
		next.ring = cur.ring
		if cur.previous != nil && subtle.ConstantTimeCompare(cur.previous.key, m.hashKey) != 1 {
			next.previous = cur.previous
		}
	}
	s.st.Store(next)
	return nil
}

// Seal drops the master, the ring and the previous master. Operations already holding the old state
// finish; key bytes are left to the garbage collector, because wiping them under a concurrent reader
// would race and Go cannot promise a wipe anyway.
func (s *Service) Seal() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.Store(nil)
}

// Sealed reports whether no master key is installed.
func (s *Service) Sealed() bool {
	return s.state() == nil
}

// StableHashChecked is StableHash for a caller that stores the digest: while sealed it refuses with
// ErrVaultSealed, because a digest under the per-process key would be a fingerprint nothing matches.
func (s *Service) StableHashChecked(value string) (string, error) {
	if s.Sealed() {
		return "", ErrVaultSealed
	}
	return s.StableHash(value), nil
}

func newMasterKeys(key []byte) (*masterKeys, error) {
	if len(key) != keyLength {
		return nil, fmt.Errorf("encryption key must be %d bytes, got %d", keyLength, len(key))
	}
	block, err := newAESCipher(key)
	if err != nil {
		return nil, fmt.Errorf("creating AES cipher: %w", err)
	}
	gcm, err := newGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating GCM: %w", err)
	}
	kek, err := deriveKEK(key)
	if err != nil {
		return nil, err
	}
	return &masterKeys{gcm: gcm, kek: kek, hashKey: append([]byte(nil), key...)}, nil
}

// LoadMaster returns the configured master key: envKey (ENCRYPTION_KEY or ENCRYPTION_KEY_FILE, base64)
// or an existing DATA_DIR/.encryption_key. It never generates one; a missing key is (nil, None, nil),
// and a key file that exists but cannot be read is an error, never a reason to make a new key.
func LoadMaster(dataDir, envKey string) ([]byte, MasterSource, error) {
	if envKey != "" {
		key, err := base64.StdEncoding.DecodeString(envKey)
		if err != nil {
			return nil, MasterSourceNone, fmt.Errorf("decoding ENCRYPTION_KEY: %w", err)
		}
		return key, MasterSourceEnv, nil
	}
	key, err := readFile(filepath.Join(dataDir, keyFileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, MasterSourceNone, nil
	}
	if err != nil {
		return nil, MasterSourceNone, fmt.Errorf("reading encryption key file: %w", err)
	}
	return key, MasterSourceDataDir, nil
}

// GenerateKeyFile makes a random master key and creates DATA_DIR/.encryption_key (0600) exclusively;
// it is only for an install with no master configured and the vault not sealed. When another process
// created the file first, its key is read and returned, so two booting processes on one data dir end
// with one key and nothing sealed under a key that is then overwritten.
func GenerateKeyFile(dataDir string) ([]byte, error) {
	key := make([]byte, keyLength)
	if _, err := randRead(key); err != nil {
		return nil, fmt.Errorf("generating encryption key: %w", err)
	}
	if err := mkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("creating key directory: %w", err)
	}
	path := filepath.Join(dataDir, keyFileName)
	err := writeFile(path, key, 0o600)
	if errors.Is(err, fs.ErrExist) {
		clear(key)
		return readWinnerKey(path)
	}
	if err != nil {
		return nil, fmt.Errorf("writing encryption key: %w", err)
	}
	return key, nil
}

// ReplaceKeyFile writes key to DATA_DIR/.encryption_key (0600) through a temporary file and a rename,
// so turning the vault seal off leaves either the old file or the whole new key, never half of one.
func ReplaceKeyFile(dataDir string, key []byte) error {
	if len(key) != keyLength {
		return fmt.Errorf("encryption key must be %d bytes, got %d", keyLength, len(key))
	}
	if err := mkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("creating key directory: %w", err)
	}
	tmp, err := os.CreateTemp(dataDir, ".encryption_key-*")
	if err != nil {
		return fmt.Errorf("creating temporary key file: %w", err)
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			if rmErr := os.Remove(name); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				slog.Warn("removing a temporary key file failed", "error", rmErr)
			}
		}
	}()
	if err := tmp.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return errors.Join(fmt.Errorf("restricting temporary key file: %w", err), tmp.Close())
	}
	if _, err := tmp.Write(key); err != nil {
		return errors.Join(fmt.Errorf("writing temporary key file: %w", err), tmp.Close())
	}
	if err := tmp.Sync(); err != nil {
		return errors.Join(fmt.Errorf("syncing temporary key file: %w", err), tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temporary key file: %w", err)
	}
	if err := os.Rename(name, filepath.Join(dataDir, keyFileName)); err != nil {
		return fmt.Errorf("installing key file: %w", err)
	}
	ok = true
	return nil
}

// RemoveKeyFile overwrites DATA_DIR/.encryption_key with zeros and removes it, once the vault seal
// holds the master; a missing file is not an error. The overwrite is best effort on copy-on-write
// and journaling file systems, which is why the seal also rotates the data key.
func RemoveKeyFile(dataDir string) error {
	path := filepath.Join(dataDir, keyFileName)
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading key file: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // path is DATA_DIR/.encryption_key
	if err != nil {
		return fmt.Errorf("opening key file: %w", err)
	}
	_, werr := f.Write(make([]byte, info.Size()))
	if err := errors.Join(werr, f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("overwriting key file: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("removing key file: %w", err)
	}
	return nil
}

// KeyFileExists reports whether DATA_DIR/.encryption_key is present.
func KeyFileExists(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, keyFileName))
	return err == nil
}

// winnerWait bounds how long GenerateKeyFile waits for a concurrent creator to finish its write.
var winnerWait = 2 * time.Second

// readWinnerKey reads a key file another process created, waiting briefly while its write completes.
func readWinnerKey(path string) ([]byte, error) {
	deadline := time.Now().Add(winnerWait)
	for {
		key, err := readFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading encryption key file: %w", err)
		}
		if len(key) >= keyLength || time.Now().After(deadline) {
			if len(key) != keyLength {
				return nil, fmt.Errorf("encryption key must be %d bytes, got %d", keyLength, len(key))
			}
			return key, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// writeNewFile creates path exclusively (O_EXCL), so an existing key file is never truncated; an
// existing file is reported as fs.ErrExist.
func writeNewFile(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm) //nolint:gosec // path is DATA_DIR/.encryption_key
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Sync(); err != nil {
		return errors.Join(err, f.Close())
	}
	return f.Close()
}
