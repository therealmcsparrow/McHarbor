// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"regexp"
	"strings"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

var nits3Drivers = []coredb.Driver{coredb.DriverSQLite, coredb.DriverPostgres, coredb.DriverMySQL, coredb.DriverMSSQL}

// TestUnprintedVersionsFlagIsACaseNotABareExists: a bare EXISTS in a select list is not a value on
// SQL Server, so the "tried" flag is a CASE and survives every dialect's translation.
func TestUnprintedVersionsFlagIsACaseNotABareExists(t *testing.T) {
	bare := regexp.MustCompile(`(?i),\s*EXISTS\s*\(`)
	for _, d := range nits3Drivers {
		sqlText := coredb.TranslateStatement(d, unprintedVersionsSQL)
		if bare.MatchString(sqlText) {
			t.Errorf("%s: a bare EXISTS sits in the select list:\n%s", d, sqlText)
		}
		if strings.Count(strings.ToUpper(sqlText), "CASE WHEN EXISTS") != 2 {
			t.Errorf("%s: the tried flag is not a CASE in both branches:\n%s", d, sqlText)
		}
	}
}

// TestPruneSecretVersionsReadsTheNewestThroughADerivedTable: MySQL error 1093 refuses a DELETE whose
// subquery names its own table directly; the newest version must come through a derived table.
func TestPruneSecretVersionsReadsTheNewestThroughADerivedTable(t *testing.T) {
	direct := regexp.MustCompile(`(?is)\(\s*SELECT\s+MAX\(version\)\s+FROM\s+secret_versions`)
	derived := regexp.MustCompile(`(?is)FROM\s*\(\s*SELECT\s+MAX\(version\)\s+AS\s+\w+\s+FROM\s+secret_versions[^()]*\)\s*AS\s+\w+`)
	for _, d := range nits3Drivers {
		sqlText := coredb.TranslateStatement(d, pruneVersionHistorySQL)
		if direct.MatchString(sqlText) {
			t.Errorf("%s: the prune reads secret_versions directly in its own DELETE:\n%s", d, sqlText)
		}
		if !derived.MatchString(sqlText) {
			t.Errorf("%s: the prune no longer reads through a derived table:\n%s", d, sqlText)
		}
	}
}

// TestPruneSecretVersionsKeepsTheNewest runs the statement on SQLite: only the retention window stays.
func TestPruneSecretVersionsKeepsTheNewest(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	sec, _, cerr := svc.Create(context.Background(), "user1", "", CreateRequest{Name: "PRUNE_ME", Scope: ScopeGlobal, Value: "strong-Value-0042"})
	if cerr != nil {
		t.Fatal(cerr)
	}
	for v := 1; v <= versionRetention+3; v++ {
		if _, err := database.Exec(`INSERT INTO secret_versions (id, secret_id, version, value, created_at) VALUES (?, ?, ?, 'x', 'now')`, "v"+string(rune('a'+v)), sec.ID, v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(pruneVersionHistorySQL, sec.ID, sec.ID, versionRetention); err != nil {
		t.Fatal(err)
	}
	var n, oldest int
	if err := database.QueryRow("SELECT COUNT(*), MIN(version) FROM secret_versions WHERE secret_id = ?", sec.ID).Scan(&n, &oldest); err != nil {
		t.Fatal(err)
	}
	if n != versionRetention || oldest != 4 {
		t.Fatalf("kept %d versions from %d", n, oldest)
	}
}

// TestBackfillCopyLeakPrintsFingerprintsEarlierCopies: a copy stored before copies were printed gets
// its prints once; a second backfill leaves it alone, and a weak copy never loops the walk.
func TestBackfillCopyLeakPrintsFingerprintsEarlierCopies(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	applySecretsMigration(t, database, "182_secret_sources.sql")
	applyLeakPrintSchema(t, database)
	ctx := context.Background()
	if _, err := database.Exec(`INSERT INTO secret_sources (id, name, provider_type, environment_id, config, credentials_secret_id, mode, created_at, updated_at)
		VALUES ('src1', 'vault', 'hashicorp', NULL, 'c', 'x', 'copy', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	put := func(ref, value string) {
		sealed, err := svc.enc.Encrypt(value)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec("INSERT INTO secret_source_copies (source_id, ref, value, synced_at) VALUES ('src1', ?, ?, 'x')", ref, sealed); err != nil {
			t.Fatal(err)
		}
	}
	put("ext://vault/db#pw", "strong-Value-0042-copy")
	put("ext://vault/db#weak", "abc")
	res, err := svc.BackfillCopyLeakPrints(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Printed != 2 || res.Unopenable != 0 {
		t.Fatalf("first backfill = %+v", res)
	}
	var n int
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_copy_leak_prints WHERE ref = 'ext://vault/db#pw'").Scan(&n); err != nil || n == 0 {
		t.Fatalf("the copy has %d prints (%v)", n, err)
	}
	again, err := svc.BackfillCopyLeakPrints(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if again.Printed != 1 {
		// Only the weak copy has no print row to skip it, and it prints nothing again.
		t.Fatalf("second backfill = %+v, want only the weak copy revisited", again)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_copy_leak_prints WHERE ref = 'ext://vault/db#pw'").Scan(&n); err != nil || n == 0 {
		t.Fatalf("the copy lost its prints (%d, %v)", n, err)
	}
}

// TestBackfillCopyLeakPrintsSetsAsideAnUnopenableCopy: a copy that will not open is marked and not
// walked again until the retry interval; it never loads into the index as a print.
func TestBackfillCopyLeakPrintsSetsAsideAnUnopenableCopy(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	applySecretsMigration(t, database, "182_secret_sources.sql")
	applyLeakPrintSchema(t, database)
	ctx := context.Background()
	if _, err := database.Exec(`INSERT INTO secret_sources (id, name, provider_type, environment_id, config, credentials_secret_id, mode, created_at, updated_at)
		VALUES ('src1', 'vault', 'hashicorp', NULL, 'c', 'x', 'copy', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	good, err := svc.enc.Encrypt("strong-Value-0042-copy")
	if err != nil {
		t.Fatal(err)
	}
	for ref, v := range map[string]string{"ext://a#k": good, "ext://b#k": good[:len(good)-8] + "AAAAAAAA"} {
		if _, err := database.Exec("INSERT INTO secret_source_copies (source_id, ref, value, synced_at) VALUES ('src1', ?, ?, 'x')", ref, v); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.BackfillCopyLeakPrints(ctx)
	if err != nil || res.Printed != 1 || res.Unopenable != 1 {
		t.Fatalf("first backfill = %+v (%v)", res, err)
	}
	again, err := svc.BackfillCopyLeakPrints(ctx)
	if err != nil || again.Printed != 0 || again.Unopenable != 0 {
		t.Fatalf("the unopenable copy was walked again: %+v (%v)", again, err)
	}
	prints, err := svc.externalCopyPrints(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range prints {
		if p.Variant == LeakVariantUnopenable || p.Ref == "ext://b#k" {
			t.Fatalf("the index loaded the unopenable copy: %+v", p)
		}
	}
}
