// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dbconfig

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestDbconfigSaveAfterRingLoadsBeforeRing guards the boot order: database.json is read before the
// database (and so the key ring) opens, so a DSN saved by a node with a ring loaded must still open
// with a fresh ring-less Service built from the same master key.
func TestDbconfigSaveAfterRingLoadsBeforeRing(t *testing.T) {
	master := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32))
	ringed, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := ringed.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := ringed.LoadRing(keys); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	const dsn = "postgres://mcharbor:pw@db:5432/mcharbor"
	if err := Save(dir, ringed, Stored{Driver: string(db.DriverPostgres), DSN: dsn}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	fresh, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, fresh)
	if err != nil {
		t.Fatalf("Load with a ring-less service: %v", err)
	}
	if got == nil || got.DSN != dsn {
		t.Fatal("Load returned a different DSN than was saved")
	}
}

func TestResolveEnvDriver(t *testing.T) {
	tests := []struct {
		value string
		want  db.Driver
	}{
		{value: "", want: db.DriverSQLite},
		{value: "sqlite", want: db.DriverSQLite},
		{value: "sqlite3", want: db.DriverSQLite},
		{value: "pgsql", want: db.DriverPostgres},
		{value: "postgres", want: db.DriverPostgres},
		{value: "postgresql", want: db.DriverPostgres},
		{value: "mysql", want: db.DriverMySQL},
		{value: "MariaDB", want: db.DriverMySQL},
		{value: "mssql", want: db.DriverMSSQL},
		{value: " sqlserver ", want: db.DriverMSSQL},
		{value: "azuresql", want: db.DriverMSSQL},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv("MCHARBOR_DB_DRIVER", tt.value)
			dir := t.TempDir()
			cfg := &config.Config{DataDir: dir, DBDriver: tt.value, DBDSN: "dsn", DatabasePath: dir + "/mcharbor.db"}

			got, source, err := Resolve(cfg, nil, nil)
			if err != nil {
				t.Fatalf("Resolve() with MCHARBOR_DB_DRIVER=%q: %v", tt.value, err)
			}
			if got.Driver != tt.want || source != SourceEnv {
				t.Fatalf("Resolve() with MCHARBOR_DB_DRIVER=%q = (%q, %q), want (%q, %q)",
					tt.value, got.Driver, source, tt.want, SourceEnv)
			}
		})
	}
}

func TestResolveRefusesUnknownEnvDriver(t *testing.T) {
	for _, value := range []string{"oracle", "postgress", "sql-server"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("MCHARBOR_DB_DRIVER", value)
			dir := t.TempDir()
			cfg := &config.Config{DataDir: dir, DBDriver: value, DatabasePath: dir + "/mcharbor.db"}

			got, _, err := Resolve(cfg, nil, nil)
			if err == nil {
				t.Fatalf("Resolve() with MCHARBOR_DB_DRIVER=%q opened %q, want a refusal", value, got.Driver)
			}
			if !strings.Contains(err.Error(), value) {
				t.Fatalf("refusal %q does not name the value %q", err, value)
			}
		})
	}
}
