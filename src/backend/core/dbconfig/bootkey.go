// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dbconfig

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// BootKeyFileName is the per-install key that seals the DSN while the vault seal is on. It sits
// outside the seal on purpose: the database must open before anyone unseals.
const BootKeyFileName = ".boot_key"

const (
	bootPrefix    = "boot:v1:"
	bootAAD       = "mcharbor/boot-dsn/v1"
	bootKeyLength = 32
	bootNonceLen  = 12
)

// ErrSealedDSN means database.json holds a DSN sealed with the master key, and the master is not
// installed because the vault is sealed; the database cannot be found until the DSN is re-saved.
var ErrSealedDSN = errors.New("database.json is sealed with the master key and none is configured")

// BootKeyExists reports whether the boot key is present, which is what puts Save in boot form.
func BootKeyExists(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, BootKeyFileName))
	return err == nil
}

// BootSealed reports whether database.json holds a DSN in boot form, so the seal status can say the
// connection string is protected by the boot key, outside the seal.
func BootSealed(dataDir string) (bool, error) {
	disk, err := readDisk(dataDir)
	if err != nil || disk == nil {
		return false, err
	}
	return strings.HasPrefix(disk.DSN, bootPrefix), nil
}

func readDisk(dataDir string) (*onDisk, error) {
	raw, err := os.ReadFile(FilePath(dataDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading database config: %w", err)
	}
	var disk onDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		return nil, fmt.Errorf("decoding database config: %w", err)
	}
	return &disk, nil
}

// ensureBootKey returns the boot key, creating it exclusively (0600) when absent, so two processes
// never write two different keys.
func ensureBootKey(dataDir string) ([]byte, error) {
	path := filepath.Join(dataDir, BootKeyFileName)
	if key, err := readBootKey(path); err == nil {
		return key, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, bootKeyLength)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generating boot key: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("creating data directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // path is DATA_DIR/.boot_key
	if errors.Is(err, fs.ErrExist) {
		return readBootKey(path)
	}
	if err != nil {
		return nil, fmt.Errorf("creating boot key: %w", err)
	}
	_, werr := f.Write(key)
	if err := errors.Join(werr, f.Sync(), f.Close()); err != nil {
		return nil, fmt.Errorf("writing boot key: %w", err)
	}
	return key, nil
}

func readBootKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path) //nolint:gosec // path is DATA_DIR/.boot_key
	if err != nil {
		return nil, err
	}
	if len(key) != bootKeyLength {
		return nil, fmt.Errorf("boot key must be %d bytes, got %d", bootKeyLength, len(key))
	}
	return key, nil
}

func bootAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("creating boot cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

func sealBoot(dataDir, plain string) (string, error) {
	key, err := ensureBootKey(dataDir)
	if err != nil {
		return "", err
	}
	defer clear(key)
	aead, err := bootAEAD(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, bootNonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generating nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, []byte(plain), []byte(bootAAD))), nil
}

func openBoot(dataDir, body string) (string, error) {
	key, err := readBootKey(filepath.Join(dataDir, BootKeyFileName))
	if err != nil {
		return "", fmt.Errorf("reading boot key: %w", err)
	}
	defer clear(key)
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil || len(data) < bootNonceLen {
		return "", errors.New("malformed boot-sealed DSN")
	}
	aead, err := bootAEAD(key)
	if err != nil {
		return "", err
	}
	plain, err := aead.Open(nil, data[:bootNonceLen], data[bootNonceLen:], []byte(bootAAD))
	if err != nil {
		return "", errors.New("the boot key does not open the stored DSN")
	}
	return string(plain), nil
}

// ConvertToBoot creates the boot key and re-saves database.json in boot form; the vault seal runs it
// before it removes the master, and it is idempotent, so a crash mid-enable is finished by a retry.
func ConvertToBoot(dataDir string, enc *encryption.Service) error {
	if _, err := ensureBootKey(dataDir); err != nil {
		return err
	}
	stored, err := Load(dataDir, enc)
	if err != nil || stored == nil {
		return err
	}
	return save(dataDir, enc, *stored, true)
}

// ConvertToMaster re-saves database.json under the master key (v1) and removes the boot key; turning
// the vault seal off runs it while the master is installed.
func ConvertToMaster(dataDir string, enc *encryption.Service) error {
	stored, err := Load(dataDir, enc)
	if err != nil {
		return err
	}
	if stored != nil {
		if err := save(dataDir, enc, *stored, false); err != nil {
			return err
		}
	}
	if err := os.Remove(filepath.Join(dataDir, BootKeyFileName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing boot key: %w", err)
	}
	return nil
}
