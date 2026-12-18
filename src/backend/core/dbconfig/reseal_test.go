// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dbconfig

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

func masterService(t *testing.T, b byte) *encryption.Service {
	t.Helper()
	enc, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

// TestDbconfigResealedAfterMasterChange guards the config-route master change: database.json sealed
// under the old master opens with ENCRYPTION_KEY_PREVIOUS, is re-saved under the new master, and
// then opens with the new master alone, so the previous key can be removed.
func TestDbconfigResealedAfterMasterChange(t *testing.T) {
	dir := t.TempDir()
	const dsn = "postgres://mcharbor:pw@db:5432/mcharbor"
	old := masterService(t, 1)
	if err := Save(dir, old, Stored{Driver: string(db.DriverPostgres), DSN: dsn}); err != nil {
		t.Fatal(err)
	}

	cur := masterService(t, 2)
	if moved, err := ResealPrevious(dir, cur); err != nil || moved {
		t.Fatalf("ResealPrevious without a previous master = %v, %v; want false, nil", moved, err)
	}
	if err := cur.SetPreviousMaster(bytes.Repeat([]byte{1}, 32)); err != nil {
		t.Fatal(err)
	}
	if sealed, err := SealedWithPrevious(dir, cur); err != nil || !sealed {
		t.Fatalf("SealedWithPrevious before the reseal = %v, %v; want true", sealed, err)
	}
	moved, err := ResealPrevious(dir, cur)
	if err != nil || !moved {
		t.Fatalf("ResealPrevious = %v, %v; want true", moved, err)
	}
	if sealed, err := SealedWithPrevious(dir, cur); err != nil || sealed {
		t.Fatalf("SealedWithPrevious after the reseal = %v, %v; want false", sealed, err)
	}
	if again, err := ResealPrevious(dir, cur); err != nil || again {
		t.Fatalf("a second ResealPrevious = %v, %v; want false", again, err)
	}

	alone := masterService(t, 2)
	got, err := Load(dir, alone)
	if err != nil || got == nil || got.DSN != dsn || got.Driver != string(db.DriverPostgres) {
		t.Fatalf("Load with the new master alone failed: %v", err)
	}
	raw, err := os.ReadFile(FilePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	var disk onDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatal(err)
	}
	if _, format := encryption.KidOf(disk.DSN); format != "v1" {
		t.Fatalf("resealed DSN format %q, want v1 (database.json is read before the ring)", format)
	}
}

// TestResealPreviousLeavesAbsentAndPlainFiles guards the no-op cases: no file, and a file without
// a DSN, are not rewritten.
func TestResealPreviousLeavesAbsentAndPlainFiles(t *testing.T) {
	cur := masterService(t, 2)
	if err := cur.SetPreviousMaster(bytes.Repeat([]byte{1}, 32)); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if moved, err := ResealPrevious(dir, cur); err != nil || moved {
		t.Fatalf("no file: %v, %v", moved, err)
	}
	if err := Save(dir, cur, Stored{Driver: string(db.DriverSQLite), Path: "/data/x.db"}); err != nil {
		t.Fatal(err)
	}
	if moved, err := ResealPrevious(dir, cur); err != nil || moved {
		t.Fatalf("sqlite file: %v, %v", moved, err)
	}
}
