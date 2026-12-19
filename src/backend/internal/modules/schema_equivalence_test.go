// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package modules

import (
	"database/sql"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"

	_ "modernc.org/sqlite"
)

const schemaGolden = "testdata/schema_sqlite.json"

// freshSchema migrates an empty SQLite database with every linked module registered and returns
// "type name: sql" for each schema object, sorted so the result does not depend on creation order.
func freshSchema(t *testing.T) []string {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	rows, err := database.Query(`SELECT type, name, COALESCE(sql, '') FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close() //nolint:errcheck // test teardown
	var out []string
	for rows.Next() {
		var typ, name, text string
		if err := rows.Scan(&typ, &name, &text); err != nil {
			t.Fatal(err)
		}
		// A Windows checkout gives the migration files CRLF line ends, which SQLite
		// keeps in the stored SQL; compare the text, not the line ends.
		out = append(out, typ+" "+name+": "+strings.ReplaceAll(text, "\r\n", "\n"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// TestFreshSchemaMatchesGolden pins the schema a fresh database ends with, so moving a migration
// from core into a module (or dropping one) cannot change what an installation gets.
// Set MCHARBOR_UPDATE_SCHEMA_GOLDEN=1 to rewrite the golden after a reviewed schema change.
func TestFreshSchemaMatchesGolden(t *testing.T) {
	got := freshSchema(t)
	if os.Getenv("MCHARBOR_UPDATE_SCHEMA_GOLDEN") == "1" {
		raw, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(schemaGolden, append(raw, '\n'), 0o644); err != nil { //nolint:gosec // test fixture
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(schemaGolden)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		for _, g := range got {
			if !slices.Contains(want, g) {
				t.Errorf("unexpected schema object: %s", g)
			}
		}
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("missing schema object: %s", w)
			}
		}
	}
}
