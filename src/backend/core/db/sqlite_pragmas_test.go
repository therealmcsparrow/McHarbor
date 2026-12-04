// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// assertConnectionPragmas fails when any of the pragmas openSQLite promises is
// missing on a connection that was opened after the pool grew.
func assertConnectionPragmas(t *testing.T, database *sql.DB, conns int) {
	t.Helper()
	ctx := context.Background()
	held := make([]*sql.Conn, 0, conns)
	defer func() {
		for _, c := range held {
			if err := c.Close(); err != nil {
				t.Errorf("closing connection: %v", err)
			}
		}
	}()
	want := map[string]int{
		"foreign_keys":       1,
		"busy_timeout":       60000,
		"synchronous":        1,
		"temp_store":         2,
		"cache_size":         -100000,
		"wal_autocheckpoint": 1000,
	}
	for i := 0; i < conns; i++ {
		c, err := database.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
		for name, expected := range want {
			var got int
			if err := c.QueryRowContext(ctx, "PRAGMA "+name).Scan(&got); err != nil {
				t.Fatalf("connection %d PRAGMA %s: %v", i, name, err)
			}
			if got != expected {
				t.Errorf("connection %d PRAGMA %s = %d, want %d", i, name, got, expected)
			}
		}
		var mode string
		if err := c.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if mode != "wal" {
			t.Errorf("connection %d journal_mode = %q, want wal", i, mode)
		}
	}
}

// TestSQLiteDSNPragmasReachEveryNewConnection guards the DSN itself: a cold
// pool, grown connection by connection, must still carry every pragma, which
// the old warm-up loop hid because it pre-opened the whole pool.
func TestSQLiteDSNPragmasReachEveryNewConnection(t *testing.T) {
	database, err := sql.Open("sqlite", sqliteDSN(filepath.Join(t.TempDir(), "cold.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	}()
	assertConnectionPragmas(t, database, 6)
}

// TestOpenSQLiteConnectionsGrownLaterKeepPragmas guards the opened handle end to end.
func TestOpenSQLiteConnectionsGrownLaterKeepPragmas(t *testing.T) {
	database, err := openSQLite(filepath.Join(t.TempDir(), "grown.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	}()
	assertConnectionPragmas(t, database, 6)
}
