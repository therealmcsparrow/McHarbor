// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"strings"
	"testing"
)

// The cases below are the constructs plugin migration files use that the core corpus
// did not, found by applying every shipped plugin's migrations on Postgres 17,
// MySQL 8.4 and SQL Server 2022 (2026-12-20).

func TestNoteMigrationCorpusWidensColumnsIndexedInALaterStatement(t *testing.T) {
	create := "CREATE TABLE IF NOT EXISTS plugin_corpus_test_items (\n    id TEXT PRIMARY KEY,\n    state TEXT NOT NULL\n);"
	index := "CREATE INDEX IF NOT EXISTS idx_plugin_corpus_test_items_state ON plugin_corpus_test_items (state);"
	if got := TranslateStatement(DriverMySQL, create); strings.Contains(got, "state VARCHAR(") {
		t.Fatalf("state widened before the corpus named its index:\n%s", got)
	}
	NoteMigrationCorpus(create + "\n" + index)
	if got := TranslateStatement(DriverMySQL, create); !strings.Contains(got, "state VARCHAR(191)") {
		t.Fatalf("MySQL left the indexed column TEXT:\n%s", got)
	}
	if got := TranslateStatement(DriverMSSQL, create); !strings.Contains(got, "state NVARCHAR(450)") {
		t.Fatalf("SQL Server left the indexed column NVARCHAR(MAX):\n%s", got)
	}
}

func TestPostgresTranslatesBlob(t *testing.T) {
	got := TranslateStatement(DriverPostgres, "CREATE TABLE t (id TEXT PRIMARY KEY, document BLOB NOT NULL);")
	if !strings.Contains(got, "document BYTEA NOT NULL") {
		t.Fatalf("BLOB not translated:\n%s", got)
	}
}

func TestMSSQLSizedVarcharIsUnicode(t *testing.T) {
	got := TranslateStatement(DriverMSSQL, "ALTER TABLE plugin_x_routes ADD COLUMN prefix_key VARCHAR(191) NOT NULL DEFAULT '';")
	if !strings.Contains(got, "NVARCHAR(450)") || strings.Contains(got, " VARCHAR(191)") {
		t.Fatalf("VARCHAR(191) not widened to the keyed NVARCHAR(450):\n%s", got)
	}
}

func TestReservedWordQuotedInAddColumn(t *testing.T) {
	if got := TranslateStatement(DriverMSSQL, "ALTER TABLE plugin_reporting_reports ADD COLUMN plan TEXT NOT NULL DEFAULT '';"); !strings.Contains(got, "[plan]") {
		t.Fatalf("plan not bracketed on SQL Server:\n%s", got)
	}
	if got := TranslateStatement(DriverMySQL, "ALTER TABLE plugin_x ADD COLUMN release TEXT NOT NULL DEFAULT '';"); !strings.Contains(got, "`release`") {
		t.Fatalf("release not quoted on MySQL:\n%s", got)
	}
	if got := TranslateStatement(DriverMySQL, "CREATE TABLE plugin_x (\n    id TEXT PRIMARY KEY,\n    release TEXT NOT NULL\n);"); !strings.Contains(got, "`release`") {
		t.Fatalf("release column not quoted on MySQL:\n%s", got)
	}
}

func TestJSONScalarsTranslate(t *testing.T) {
	stmt := "UPDATE r SET document = CASE WHEN json_valid(document) THEN json_set(document, '$.meta.report_type', 'w') ELSE document END WHERE json_extract(document, '$.meta.report_type') = 'c';"
	pg := TranslateStatement(DriverPostgres, stmt)
	for _, want := range []string{"((document) IS JSON)", "jsonb_set((document)::jsonb, '{meta,report_type}', to_jsonb(CAST('w' AS text)))::text", "(document::jsonb #>> '{meta,report_type}')"} {
		if !strings.Contains(pg, want) {
			t.Fatalf("Postgres translation lacks %q:\n%s", want, pg)
		}
	}
	ms := TranslateStatement(DriverMSSQL, stmt)
	for _, want := range []string{"(ISJSON(document) = 1)", "JSON_MODIFY(document, '$.meta.report_type', 'w')", "JSON_VALUE(document, '$.meta.report_type')"} {
		if !strings.Contains(ms, want) {
			t.Fatalf("SQL Server translation lacks %q:\n%s", want, ms)
		}
	}
	if my := TranslateStatement(DriverMySQL, stmt); !strings.Contains(my, "JSON_UNQUOTE(JSON_EXTRACT(document, '$.meta.report_type'))") {
		t.Fatalf("MySQL nested json_extract not unquoted:\n%s", my)
	}
}

// TestMSSQLSpelledOutKeyWidthMatchesKeyedText pins that VARCHAR(191), the MySQL key width a
// plugin writes by hand on a foreign-key column, becomes the NVARCHAR(450) the referenced
// TEXT primary key becomes; SQL Server refuses a foreign key between differing lengths.
func TestMSSQLSpelledOutKeyWidthMatchesKeyedText(t *testing.T) {
	parent := TranslateStatement(DriverMSSQL, "CREATE TABLE p (id TEXT PRIMARY KEY);")
	child := TranslateStatement(DriverMSSQL, "CREATE TABLE c (route_id VARCHAR(191) NOT NULL REFERENCES p (id), note VARCHAR(40));")
	if !strings.Contains(parent, "id NVARCHAR(450)") || !strings.Contains(child, "route_id NVARCHAR(450)") {
		t.Fatalf("key widths differ:\n%s\n%s", parent, child)
	}
	if !strings.Contains(child, "note NVARCHAR(40)") {
		t.Fatalf("an unrelated VARCHAR width changed:\n%s", child)
	}
}
