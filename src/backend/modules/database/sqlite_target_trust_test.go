// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// TestOpenTargetDistrustsAnOperatorNamedSQLiteFile: the path is typed by an operator, so a file
// that is not an intact database is refused with its own code, and a good one is opened with
// trusted_schema off so its views and triggers cannot call SQL functions.
func TestOpenTargetDistrustsAnOperatorNamedSQLiteFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	damaged := filepath.Join(dir, "damaged.db")
	header := append([]byte("SQLite format 3\x00"), bytes.Repeat([]byte{0xff}, 4080)...)
	if err := os.WriteFile(damaged, header, 0o600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(foreign, bytes.Repeat([]byte("not a database\n"), 400), 0o600); err != nil {
		t.Fatal(err)
	}
	corrupt := corruptSQLiteFile(t, filepath.Join(dir, "corrupt.db"))
	for _, path := range []string{damaged, foreign, corrupt} {
		db, err := openTarget(ctx, driverSQLite, "", path)
		if err == nil {
			closeutil.Report(db.Close(), "target")
			t.Fatalf("openTarget(%s) trusted a file that is not an intact database", filepath.Base(path))
		}
		if !errors.Is(err, errSQLiteIntegrity) || classify(err) != i18n.ErrDatabaseSQLiteIntegrity {
			t.Fatalf("openTarget(%s) = %v (code %s), want errSQLiteIntegrity", filepath.Base(path), err, classify(err))
		}
	}

	db, err := openTarget(ctx, driverSQLite, "", filepath.Join(dir, "fresh.db"))
	if err != nil {
		t.Fatalf("a fresh target was refused: %v", err)
	}
	defer func() { closeutil.Report(db.Close(), "target") }()
	var trusted int
	if err := db.QueryRowContext(ctx, "PRAGMA trusted_schema").Scan(&trusted); err != nil {
		t.Fatal(err)
	}
	if trusted != 0 {
		t.Fatalf("trusted_schema = %d on the operator-named target, want 0", trusted)
	}
}

// corruptSQLiteFile writes a real database with enough rows to span many pages, then overwrites a
// page in the middle, so the header opens and only an integrity check notices.
func corruptSQLiteFile(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT); CREATE INDEX t_v ON t(v)"); err != nil {
		t.Fatal(err)
	}
	for i := range 2000 {
		if _, err := db.Exec("INSERT INTO t (v) VALUES (?)", strings.Repeat("x", 40)+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	page := 4096
	if len(raw) < 6*page {
		t.Fatalf("test database is only %d bytes", len(raw))
	}
	for i := 3 * page; i < 5*page; i++ {
		raw[i] = 0x5a
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
