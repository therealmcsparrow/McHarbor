// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package config

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/keymaterial"
)

// isolateSecrets points the default secret files at an empty temp dir and clears every root
// secret variable, so the host's own /run/secrets and environment cannot leak into a test.
func isolateSecrets(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	orig := secretsDir
	secretsDir = dir
	t.Cleanup(func() { secretsDir = orig })
	for _, v := range []string{"MCHARBOR_SECRET", "MCHARBOR_SECRET_FILE", "ENCRYPTION_KEY", "ENCRYPTION_KEY_FILE",
		"MCHARBOR_MASTER_KEY_FILE", "MCHARBOR_DB_DSN", "MCHARBOR_DB_DSN_FILE", "MCHARBOR_BACKUP_KEY"} {
		t.Setenv(v, "")
	}
	return dir
}

func testKey() []byte {
	k := make([]byte, keymaterial.KeyLength)
	for i := range k {
		k[i] = byte(0xa0 + i)
	}
	return k
}

// TestMasterKeyFromTheDockerSecretComesFirst: a key in /run/secrets/mcharbor_master_key, in any
// of the three encodings, reaches the config as the base64 encryption.New reads, and wins.
func TestMasterKeyFromTheDockerSecretComesFirst(t *testing.T) {
	dir := isolateSecrets(t)
	key := testKey()
	path := filepath.Join(dir, MasterKeySecretName)
	if err := os.WriteFile(path, []byte(hex.EncodeToString(key)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENCRYPTION_KEY_FILE", writeSecret(t, "legacy", base64.StdEncoding.EncodeToString(key)))

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EncryptionKey != base64.StdEncoding.EncodeToString(key) {
		t.Fatalf("EncryptionKey = %q, want the base64 of the secret file's key", cfg.EncryptionKey)
	}
	if cfg.EncryptionKeyOrigin.Kind != keymaterial.KindSecretFile {
		t.Fatalf("origin = %+v, want the secret file", cfg.EncryptionKeyOrigin)
	}
	if len(cfg.Deprecations) != 0 {
		t.Fatalf("no variable was used, yet Deprecations = %+v", cfg.Deprecations)
	}
}

// TestMasterKeyFileBeatsEncryptionKeyFile: MCHARBOR_MASTER_KEY_FILE is second in the order.
func TestMasterKeyFileBeatsEncryptionKeyFile(t *testing.T) {
	isolateSecrets(t)
	key := base64.StdEncoding.EncodeToString(testKey())
	master := writeSecret(t, "master", key)
	t.Setenv("MCHARBOR_MASTER_KEY_FILE", master)
	t.Setenv("ENCRYPTION_KEY_FILE", writeSecret(t, "legacy", key))
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EncryptionKeyOrigin.Var != "MCHARBOR_MASTER_KEY_FILE" || cfg.EncryptionKey != key {
		t.Fatalf("origin = %+v key = %q, want MCHARBOR_MASTER_KEY_FILE", cfg.EncryptionKeyOrigin, cfg.EncryptionKey)
	}
}

// TestEncryptionKeyVariableStillBootsAndWarns is the CEO decision of 2026-12-20: ENCRYPTION_KEY
// keeps working byte for byte, and is reported as deprecated with the file that replaces it.
func TestEncryptionKeyVariableStillBootsAndWarns(t *testing.T) {
	dir := isolateSecrets(t)
	t.Setenv("ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("MCHARBOR_DB_DSN", "postgres://u:p@db/x")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EncryptionKey != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("ENCRYPTION_KEY must reach the config verbatim, got %q", cfg.EncryptionKey)
	}
	want := map[string]string{
		"ENCRYPTION_KEY":  filepath.ToSlash(filepath.Join(dir, MasterKeySecretName)),
		"MCHARBOR_DB_DSN": filepath.ToSlash(filepath.Join(dir, DBDSNSecretName)),
	}
	if len(cfg.Deprecations) != len(want) {
		t.Fatalf("Deprecations = %+v, want %v", cfg.Deprecations, want)
	}
	for _, d := range cfg.Deprecations {
		if want[d.Var] != d.Use {
			t.Errorf("deprecation %+v, want %s -> %s", d, d.Var, want[d.Var])
		}
	}
}

// TestDSNAndSessionSecretFromDockerSecrets: both read their /run/secrets file before any variable.
func TestDSNAndSessionSecretFromDockerSecrets(t *testing.T) {
	dir := isolateSecrets(t)
	for name, value := range map[string]string{DBDSNSecretName: "postgres://u:pw@db:5432/m\n", SessionSecretName: "session-secret\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBDSN != "postgres://u:pw@db:5432/m" || cfg.DBDSNOrigin.Kind != keymaterial.KindSecretFile {
		t.Errorf("DBDSN = %q from %+v, want the secret file", cfg.DBDSN, cfg.DBDSNOrigin)
	}
	if cfg.Secret != "session-secret" || cfg.SecretOrigin.Kind != keymaterial.KindSecretFile {
		t.Errorf("Secret = %q from %+v, want the secret file", cfg.Secret, cfg.SecretOrigin)
	}
}

// TestDisagreeingSourcesRefuseToStart: a secret file and a variable holding different keys
// would leave the node unable to say which one sealed its data.
func TestDisagreeingSourcesRefuseToStart(t *testing.T) {
	dir := isolateSecrets(t)
	if err := os.WriteFile(filepath.Join(dir, MasterKeySecretName), []byte(base64.StdEncoding.EncodeToString(testKey())), 0o400); err != nil {
		t.Fatal(err)
	}
	other := testKey()
	other[0] ^= 1
	t.Setenv("ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(other))
	if _, err := Load(); !errors.Is(err, ErrSecretSourceConflict) {
		t.Fatalf("Load error = %v, want ErrSecretSourceConflict", err)
	}
}

// TestMasterKeySecretFileMustHoldAKey: a mounted master-key file that is not a key stops the
// start instead of booting on a key nobody meant.
func TestMasterKeySecretFileMustHoldAKey(t *testing.T) {
	dir := isolateSecrets(t)
	if err := os.WriteFile(filepath.Join(dir, MasterKeySecretName), []byte("not-a-key"), 0o400); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); !errors.Is(err, keymaterial.ErrInvalidKey) {
		t.Fatalf("Load error = %v, want ErrInvalidKey", err)
	}
}

// TestUnreadBackupKeyVariableIsReported: MCHARBOR_BACKUP_KEY was never read, so setting it warns.
func TestUnreadBackupKeyVariableIsReported(t *testing.T) {
	isolateSecrets(t)
	t.Setenv("MCHARBOR_BACKUP_KEY", "something")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Deprecations) != 1 || cfg.Deprecations[0].Var != "MCHARBOR_BACKUP_KEY" {
		t.Fatalf("Deprecations = %+v, want MCHARBOR_BACKUP_KEY", cfg.Deprecations)
	}
}
