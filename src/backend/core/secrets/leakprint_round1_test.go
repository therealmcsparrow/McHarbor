// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// applySecretsMigration runs one of the secrets module's migrations, which this package cannot register.
func applySecretsMigration(t *testing.T, database *sql.DB, name string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "modules", "secrets", "migrations", name))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range strings.Split(string(raw), ";") {
		var lines []string
		for _, line := range strings.Split(stmt, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "--") {
				lines = append(lines, line)
			}
		}
		if body := strings.TrimSpace(strings.Join(lines, "\n")); body != "" {
			if _, err := database.Exec(body); err != nil {
				t.Fatalf("applying %s: %v\n%s", name, err, body)
			}
		}
	}
}

// TestUnopenableVersionIsRetriedAndNeverWeak: a value that does not open during a backfill is marked
// unopenable, never listed weak, and is fingerprinted by the next backfill once it opens again.
func TestUnopenableVersionIsRetriedAndNeverWeak(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	const value = "strong-Value-0042"
	sec, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "API_KEY", Scope: ScopeGlobal, Value: value})
	if err != nil {
		t.Fatal(err)
	}
	var sealed string
	if err := database.QueryRow("SELECT value FROM secrets WHERE id = ?", sec.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	applyLeakPrintSchema(t, database)
	// The same ciphertext with its authentication tag damaged: it cannot open.
	damaged := sealed[:len(sealed)-8] + "AAAAAAAA"
	if damaged == sealed {
		damaged = sealed[:len(sealed)-8] + "BBBBBBBB"
	}
	if _, err := database.Exec("UPDATE secrets SET value = ? WHERE id = ?", damaged, sec.ID); err != nil {
		t.Fatal(err)
	}
	res, err := svc.BackfillLeakPrints(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Unopenable != 1 || res.Printed != 0 {
		t.Fatalf("backfill over an unopenable value = %+v", res)
	}
	weak, err := svc.WeakLeakSecrets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(weak) != 0 {
		t.Fatalf("an unopenable strong value is listed weak: %+v", weak)
	}
	unopenable, err := svc.UnopenableLeakSecrets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(unopenable) != 1 || unopenable[0].ID != sec.ID {
		t.Fatalf("unopenable list = %+v", unopenable)
	}
	if _, err := database.Exec("UPDATE secrets SET value = ? WHERE id = ?", sealed, sec.ID); err != nil {
		t.Fatal(err)
	}
	// Backoff: within a day of the failed attempt it is not tried again.
	res, err = svc.BackfillLeakPrints(ctx)
	if err != nil || res.Printed != 0 || res.Unopenable != 0 {
		t.Fatalf("an unopenable value was retried at once: %+v %v", res, err)
	}
	if _, err := database.Exec("UPDATE secret_leak_prints SET updated_at = '2000-01-01T00:00:00Z' WHERE secret_id = ?", sec.ID); err != nil {
		t.Fatal(err)
	}
	res, err = svc.BackfillLeakPrints(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Printed != 1 {
		t.Fatalf("the retry did not fingerprint the value once it opened: %+v", res)
	}
	if hits := findValue(t, svc, value); len(hits) != 1 {
		t.Fatalf("hits after the retry = %+v", hits)
	}
}

// TestUnopenableVersionsDoNotStarveTheBackfill: a full batch of versions due for a retry cannot keep
// a never-tried version out of the backfill.
func TestUnopenableVersionsDoNotStarveTheBackfill(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	fresh, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "FRESH_KEY", Scope: ScopeGlobal, Value: "fresh-Value-0001"})
	if err != nil {
		t.Fatal(err)
	}
	applyLeakPrintSchema(t, database)
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		id := fmt.Sprintf("broken%04d", i)
		if _, err := tx.Exec(`INSERT INTO secrets (id, name, kind, scope, scope_key, value, version, created_at, updated_at)
			VALUES (?, ?, 'env', 'global', ?, 'v1:AAAA', 1, 'x', 'x')`, id, fmt.Sprintf("B%04d", i), "k-"+id); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO secret_leak_prints (id, secret_id, version, variant, length, anchor, digest, created_at, updated_at)
			VALUES (?, ?, 1, 'unopenable', 0, 0, '', '2000-01-01T00:00:00Z', '2000-01-01T00:00:00Z')`, "p-"+id, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BackfillLeakPrints(ctx); err != nil {
		t.Fatal(err)
	}
	if printCount(t, database, fresh.ID, 1) == 0 {
		t.Fatal("a never-tried version was starved by 1000 retries")
	}
}

// TestExternalCopyPrintsAreScannedAndGated: a copy fingerprinted at sync is found, names its source
// and reference, and is visible only with secrets.view at the source's environment.
func TestExternalCopyPrintsAreScannedAndGated(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	applySecretsMigration(t, database, "182_secret_sources.sql")
	applyLeakPrintSchema(t, database)
	ctx := context.Background()
	if _, err := database.Exec(`INSERT INTO secret_sources (id, name, provider_type, environment_id, credentials_secret_id, mode, created_at, updated_at)
		VALUES ('src1', 'vault', 'hashicorp', 'envAAA', 'c', 'copy', 'x', 'x'), ('src2', 'live', 'hashicorp', NULL, 'c', 'live', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	const value = "copied-External-Value-9"
	if err := svc.WriteCopyLeakPrints(ctx, "src1", "envAAA", "ext://vault/db#pw", value); err != nil {
		t.Fatal(err)
	}
	hits := findValue(t, svc, value)
	if len(hits) != 1 || hits[0].SourceID != "src1" || hits[0].Ref != "ext://vault/db#pw" || hits[0].SecretID != "" {
		t.Fatalf("copy hits = %+v", hits)
	}
	key := CopyKey{SourceID: "src1", Ref: "ext://vault/db#pw"}
	seen, err := svc.ViewableCopies(ctx, "user1", []CopyKey{key})
	if err != nil || !seen[key] {
		t.Fatalf("a viewer with secrets.view cannot see the copy: %v %v", seen, err)
	}
	svc.auth = roleAuthz{perms: map[string][]rbac.Permission{}}
	seen, err = svc.ViewableCopies(ctx, "user1", []CopyKey{key})
	if err != nil || seen[key] {
		t.Fatalf("a viewer without secrets.view sees the copy: %v %v", seen, err)
	}
	svc.auth = fakeAuthorizer{global: true}
	if _, err := database.Exec(`INSERT INTO secret_source_approvals (source_id, ref, resource_type, resource_id, environment_id, approved_by, approved_at)
		VALUES ('src2', 'ext://live/api#token', 'stack', 'shop', '', 'u', 'x'), ('src1', 'ext://vault/db#pw', 'stack', 'shop', '', 'u', 'x')`); err != nil {
		t.Fatal(err)
	}
	refs, err := svc.NotScannableRefs(ctx, "user1")
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].Ref != "ext://live/api#token" || refs[0].Mode != "live" {
		t.Fatalf("not-scannable refs = %+v", refs)
	}
	if err := svc.ForgetCopyLeakPrints(ctx, "src1"); err != nil {
		t.Fatal(err)
	}
	if hits := findValue(t, svc, value); len(hits) != 0 {
		t.Fatalf("a forgotten copy is still found: %+v", hits)
	}
}

// TestSystemValueReplacesPrints: a system secret written through SetSystemValue keeps no archived
// version, so its earlier prints go and the new value is found at the new version.
func TestSystemValueReplacesPrints(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	applyLeakPrintSchema(t, database)
	ctx := context.Background()
	if _, err := database.Exec(`INSERT INTO secrets (id, name, kind, scope, scope_key, value, version, system, created_at, updated_at)
		VALUES ('sys1', 'SMTP_PASS', 'password', 'global', 'k-sys1', 'x', 1, 1, 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	if err := svc.writeLeakPrints(ctx, database, "sys1", 1, "old-System-Value-1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSystemValue(ctx, "sys1", "new-System-Value-2"); err != nil {
		t.Fatal(err)
	}
	if printCount(t, database, "sys1", 1) != 0 {
		t.Fatal("the old system value's prints were kept")
	}
	if hits := findValue(t, svc, "new-System-Value-2"); len(hits) != 1 || hits[0].Version != 2 {
		t.Fatalf("new system value hits = %+v", hits)
	}
}

// TestUnpaddedBase64AndUpperHexAreFound: a value pasted as padded or unpadded standard base64, or as
// upper-case hex, is found.
func TestUnpaddedBase64AndUpperHexAreFound(t *testing.T) {
	h := testHasher(t)
	// 16 bytes, so base64 needs padding; the high bytes put '+' and '/' in it, so the URL-safe
	// print cannot stand in for the standard one.
	value := "\xfb\xff\xbf\xfb\xef\xbe-Value!x\xfa\xfe"
	idx := newLeakIndex(h, h.fingerprint("s", 1, value), nil)
	for _, text := range []string{
		base64.StdEncoding.EncodeToString([]byte(value)),
		base64.RawStdEncoding.EncodeToString([]byte(value)),
		strings.ToUpper(hex.EncodeToString([]byte(value))),
	} {
		found := false
		idx.Scan([]byte("x="+text+";"), func(LeakHit) { found = true })
		if !found {
			t.Errorf("%q was not found", text)
		}
	}
}
