// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dbconfig

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

const testDSN = "postgres://mcharbor:pw@db:5432/mcharbor"

func unsealedEnc(t *testing.T) *encryption.Service {
	t.Helper()
	enc, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

func rawDSN(t *testing.T, dir string) string {
	t.Helper()
	disk, err := readDisk(dir)
	if err != nil || disk == nil {
		t.Fatalf("readDisk = %v", err)
	}
	return disk.DSN
}

// TestBootFormOpensWhileSealed guards the sealed boot: once the seal converted database.json to boot
// form, the database is found with no master installed, and the DSN never sits in the file in clear.
func TestBootFormOpensWhileSealed(t *testing.T) {
	dir, enc := t.TempDir(), unsealedEnc(t)
	if err := Save(dir, enc, Stored{Driver: string(db.DriverPostgres), DSN: testDSN}); err != nil {
		t.Fatal(err)
	}
	if err := ConvertToBoot(dir, enc); err != nil {
		t.Fatal(err)
	}
	if raw := rawDSN(t, dir); !strings.HasPrefix(raw, bootPrefix) || strings.Contains(raw, "mcharbor:pw") {
		t.Fatalf("after ConvertToBoot the stored DSN is %.12q…, want boot form", raw)
	}
	got, err := Load(dir, encryption.NewSealed())
	if err != nil || got.DSN != testDSN {
		t.Fatalf("Load while sealed = %v", err)
	}
	if ok, err := BootSealed(dir); err != nil || !ok {
		t.Fatalf("BootSealed = %v, %v", ok, err)
	}
	if err := ConvertToBoot(dir, encryption.NewSealed()); err != nil {
		t.Fatalf("ConvertToBoot must be idempotent, even sealed: %v", err)
	}

	// While the boot key exists, an ordinary Save (the database settings page) keeps boot form.
	if err := Save(dir, enc, Stored{Driver: string(db.DriverPostgres), DSN: testDSN + "2"}); err != nil {
		t.Fatal(err)
	}
	if raw := rawDSN(t, dir); !strings.HasPrefix(raw, bootPrefix) {
		t.Fatal("Save with a boot key present must write boot form")
	}

	if err := ConvertToMaster(dir, enc); err != nil {
		t.Fatal(err)
	}
	if raw := rawDSN(t, dir); !strings.HasPrefix(raw, "enc:v1:") || BootKeyExists(dir) {
		t.Fatal("ConvertToMaster must write v1 and remove the boot key")
	}
	if got, err := Load(dir, enc); err != nil || got.DSN != testDSN+"2" {
		t.Fatalf("Load after ConvertToMaster = %v", err)
	}
}

// TestMasterSealedDSNWhileSealedIsNamed guards the boot error: a v1 DSN cannot open without the
// master, and the operator is told why rather than shown a cipher error.
func TestMasterSealedDSNWhileSealedIsNamed(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, unsealedEnc(t), Stored{Driver: string(db.DriverPostgres), DSN: testDSN}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir, encryption.NewSealed()); !errors.Is(err, ErrSealedDSN) {
		t.Fatalf("Load of a v1 DSN while sealed = %v, want ErrSealedDSN", err)
	}
}

// TestBootFormRefusesAnotherKey guards the boot cipher: a different boot key, or an edited
// ciphertext, does not open the DSN.
func TestBootFormRefusesAnotherKey(t *testing.T) {
	dir, enc := t.TempDir(), unsealedEnc(t)
	if err := ConvertToBoot(dir, enc); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, enc, Stored{Driver: string(db.DriverPostgres), DSN: testDSN}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, BootKeyFileName)); err != nil || (info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/') {
		t.Fatalf("boot key mode = %v, %v; want 0600", info, err)
	}
	if err := os.WriteFile(filepath.Join(dir, BootKeyFileName), bytes.Repeat([]byte{1}, bootKeyLength), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir, encryption.NewSealed()); err == nil {
		t.Fatal("another boot key must not open the DSN")
	}
}
