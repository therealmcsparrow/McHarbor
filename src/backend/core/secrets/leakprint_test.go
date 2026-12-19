// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// applyLeakPrintSchema runs the secrets module's migration 185, which this package cannot register.
func applyLeakPrintSchema(t *testing.T, database *sql.DB) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "modules", "secrets", "migrations", "185_secret_leak_prints.sql"))
	if err != nil {
		t.Fatalf("reading migration 185: %v", err)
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
				t.Fatalf("applying migration 185: %v\n%s", err, body)
			}
		}
	}
}

func testHasher(t *testing.T) *leakHasher {
	t.Helper()
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	h := newLeakHasher(enc)
	if h == nil {
		t.Fatal("no hasher")
	}
	return h
}

func randomValue(r *rand.Rand, n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_/+=:@!"
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[r.IntN(len(alphabet))]
	}
	return string(b)
}

func randomText(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.IntN(256))
	}
	return b
}

// TestLeakMatcherFindsEveryVariantAtAnyOffset is the matcher property test: a planted value, in
// every encoding it is printed in, at a random offset in random text, is always found, at that
// offset, as that secret, version and variant.
func TestLeakMatcherFindsEveryVariantAtAnyOffset(t *testing.T) {
	h := testHasher(t)
	r := rand.New(rand.NewPCG(1, 2))
	for trial := 0; trial < 200; trial++ {
		value := randomValue(r, 12+r.IntN(60))
		id := fmt.Sprintf("s%d", trial)
		prints := h.fingerprint(id, 3, value)
		// Decoys: other secrets in the same index must not disturb the match.
		for d := 0; d < 5; d++ {
			prints = append(prints, h.fingerprint(fmt.Sprintf("decoy%d", d), 1, randomValue(r, 20))...)
		}
		idx := newLeakIndex(h, prints, map[string]int{id: 3})
		for _, v := range leakVariants(value) {
			text := randomText(r, len(v[1])+1+r.IntN(4096))
			off := r.IntN(len(text) - len(v[1]) + 1)
			copy(text[off:], v[1])
			found := false
			idx.Scan(text, func(hit LeakHit) {
				if hit.SecretID == id && hit.Version == 3 && hit.Variant == v[0] && hit.Offset == off && hit.Length == len(v[1]) {
					found = true
				}
			})
			if !found {
				t.Fatalf("trial %d: variant %s planted at %d was not found", trial, v[0], off)
			}
		}
		// The value at the very start and the very end of a text are found too.
		edge := append([]byte(value), randomText(r, 9)...)
		edge = append(randomText(r, 3), edge...)
		edge = append(edge, value...)
		hits := 0
		idx.Scan(edge, func(hit LeakHit) {
			if hit.SecretID == id && hit.Variant == LeakVariantRaw {
				hits++
			}
		})
		if hits != 2 {
			t.Fatalf("trial %d: %d raw hits at the edges, want 2", trial, hits)
		}
	}
	// The shortest printable value, exactly one window long, is found as the whole text and as
	// the very last window of a longer one.
	short := "Xy7#kq92"
	idx := newLeakIndex(h, h.fingerprint("short", 1, short), nil)
	for _, text := range []string{short, "some text before " + short} {
		found := false
		idx.Scan([]byte(text), func(hit LeakHit) { found = found || hit.Offset == len(text)-len(short) })
		if !found {
			t.Fatalf("an 8-byte value ending the text %q was not found", text)
		}
	}
}

// TestLeakMatcherNoFalseHitOnRandomText: 10 MiB of random bytes against a few hundred prints
// produces no hit, because a hit is a keyed digest match of the whole span.
func TestLeakMatcherNoFalseHitOnRandomText(t *testing.T) {
	h := testHasher(t)
	r := rand.New(rand.NewPCG(7, 9))
	var prints []LeakPrint
	for i := 0; i < 300; i++ {
		prints = append(prints, h.fingerprint(fmt.Sprintf("s%d", i), 1, randomValue(r, 16+r.IntN(40)))...)
	}
	idx := newLeakIndex(h, prints, nil)
	text := randomText(r, 10<<20)
	idx.Scan(text, func(hit LeakHit) {
		t.Fatalf("false hit: %+v", hit)
	})
}

// TestShortAndWeakValuesAreNeverPrinted: a value under 8 bytes, or a short one-class value, yields
// only a weak marker with no digest, and the index never loads it.
func TestShortAndWeakValuesAreNeverPrinted(t *testing.T) {
	h := testHasher(t)
	r := rand.New(rand.NewPCG(3, 4))
	for n := 0; n < LeakAnchorWidth; n++ {
		v := randomValue(r, n)
		prints := h.fingerprint("s", 1, v)
		if len(prints) != 1 || prints[0].Variant != LeakVariantWeak || prints[0].Digest != "" || prints[0].Length != 0 {
			t.Fatalf("a %d-byte value was printed: %+v", n, prints)
		}
		idx := newLeakIndex(h, prints, nil)
		if !idx.Empty() {
			t.Fatalf("a %d-byte value reached the index", n)
		}
	}
	for _, weak := range []string{"changeme", "postgres", "12345678", "PASSWORDS"} {
		if !WeakLeakValue(weak) {
			t.Errorf("%q should be weak", weak)
		}
	}
	for _, strong := range []string{"s3cr3t-Value", "abcdefghijklmnop", "Xy7#kq92"} {
		if WeakLeakValue(strong) {
			t.Errorf("%q should be printable", strong)
		}
	}
}

func printCount(t *testing.T, database *sql.DB, secretID string, version int) int {
	t.Helper()
	var n int
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_leak_prints WHERE secret_id = ? AND version = ?", secretID, version).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func findValue(t *testing.T, svc *Service, value string) []LeakHit {
	t.Helper()
	idx, err := svc.LeakIndex(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var hits []LeakHit
	idx.Scan([]byte("prefix "+value+" suffix"), func(h LeakHit) { hits = append(hits, h) })
	return hits
}

// TestLeakPrintsWrittenOnCreateRotateRollback: each write path leaves the current version printed,
// a rotation keeps the old version's prints (old_value), and a rollback copies the restored
// version's prints without opening a value.
func TestLeakPrintsWrittenOnCreateRotateRollback(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	applyLeakPrintSchema(t, database)
	ctx := context.Background()
	v1, v2 := "first-Value-0001", "second-Value-0002"

	sec, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "API_TOKEN", Scope: ScopeGlobal, Value: v1})
	if err != nil {
		t.Fatal(err)
	}
	if printCount(t, database, sec.ID, 1) == 0 {
		t.Fatal("create wrote no prints")
	}
	if hits := findValue(t, svc, v1); len(hits) != 1 || hits[0].Version != 1 {
		t.Fatalf("v1 hits after create = %+v", hits)
	}

	if _, _, err := svc.Rotate(ctx, "user1", "", sec.ID, RotateRequest{Value: v2}); err != nil {
		t.Fatal(err)
	}
	if printCount(t, database, sec.ID, 2) == 0 {
		t.Fatal("rotate wrote no prints")
	}
	if hits := findValue(t, svc, v1); len(hits) != 1 || hits[0].Version != 1 {
		t.Fatalf("the old value is no longer found after rotate: %+v", hits)
	}

	if _, err := svc.Rollback(ctx, "user1", "", sec.ID, 1); err != nil {
		t.Fatal(err)
	}
	if printCount(t, database, sec.ID, 3) == 0 {
		t.Fatal("rollback wrote no prints")
	}
	idx, err := svc.LeakIndex(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Current[sec.ID] != 3 {
		t.Fatalf("current version = %d, want 3", idx.Current[sec.ID])
	}
	versions := map[int]bool{}
	idx.Scan([]byte(v1), func(h LeakHit) { versions[h.Version] = true })
	if !versions[3] {
		t.Fatalf("the rolled-back value is not found as version 3: %v", versions)
	}
}

// TestLeakPrintBackfillIsIdempotent: a vault written before the prints table existed is printed by
// the backfill, once; a second run opens nothing.
func TestLeakPrintBackfillIsIdempotent(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	// Written before migration 185: no prints.
	sec, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "OLD_KEY", Scope: ScopeGlobal, Value: "legacy-Value-123"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Rotate(ctx, "user1", "", sec.ID, RotateRequest{Value: "legacy-Value-456"}); err != nil {
		t.Fatal(err)
	}
	weak, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "WEAK", Scope: ScopeGlobal, Value: "changeme"})
	if err != nil {
		t.Fatal(err)
	}
	applyLeakPrintSchema(t, database)

	n, err := svc.BackfillLeakPrints(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n.Printed != 3 || n.Unopenable != 0 {
		t.Fatalf("first backfill = %+v, want 3 printed (two values, one marked weak)", n)
	}
	if printCount(t, database, sec.ID, 1) == 0 || printCount(t, database, sec.ID, 2) == 0 {
		t.Fatal("the backfill missed a retained version")
	}
	before := 0
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_leak_prints").Scan(&before); err != nil {
		t.Fatal(err)
	}
	n, err = svc.BackfillLeakPrints(ctx)
	if err != nil || n.Printed != 0 {
		t.Fatalf("second backfill = %+v (err %v), want nothing printed", n, err)
	}
	after := 0
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_leak_prints").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("the second backfill changed the prints: %d -> %d", before, after)
	}
	weakList, err := svc.WeakLeakSecrets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(weakList) != 1 || weakList[0].ID != weak.ID {
		t.Fatalf("weak list = %+v", weakList)
	}
}

// TestLeakPrintsHoldNoPlaintext: after every write path, no text column anywhere holds the value or
// any of its encodings; the prints table carries only lengths, anchors and keyed digests.
func TestLeakPrintsHoldNoPlaintext(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	applyLeakPrintSchema(t, database)
	ctx := context.Background()
	sec, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "SENTINEL", Scope: ScopeGlobal, Value: sentinelValue})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Rotate(ctx, "user1", "", sec.ID, RotateRequest{Value: sentinelValue + "-v2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rollback(ctx, "user1", "", sec.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BackfillLeakPrints(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range allTables(t, database) {
		for _, column := range textColumns(t, database, table) {
			for _, v := range leakVariants(sentinelValue) {
				var hits int
				//nolint:gosec // G202: table and column names come from sqlite_master and pragma_table_info
				query := "SELECT COUNT(*) FROM " + table + " WHERE CAST(" + column + " AS TEXT) LIKE ?"
				if err := database.QueryRow(query, "%"+v[1]+"%").Scan(&hits); err != nil {
					continue
				}
				if hits > 0 {
					t.Errorf("%s.%s holds the %s encoding of the value", table, column, v[0])
				}
			}
		}
	}
}

// TestDeliveredToFollowsRecordedReferences: a value McHarbor injects through a recorded stack
// reference is delivered to that stack's containers under any variable name (compose maps
// POSTGRES_PASSWORD to ${DB_PASSWORD}), and is a leak in any other stack or environment.
func TestDeliveredToFollowsRecordedReferences(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	sec, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "DB_PASS", Scope: ScopeGlobal, Value: "delivered-Value-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO secret_references (id, secret_id, resource_type, resource_id, resource_name, environment_id, field, ref_key)
		VALUES ('r1', ?, 'stack', 'stk1', 'shop', 'envAAA', 'DB_PASSWORD', 'k1')`, sec.ID); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		env, stack, container string
		want                  bool
	}{
		{"envAAA", "shop", "shop-db-1", true},
		{"envAAA", "blog", "blog-db-1", false},
		{"envBBB", "shop", "shop-db-1", false},
		{"envAAA", "", "loose", false},
	}
	for _, c := range cases {
		got, err := svc.DeliveredTo(ctx, sec.ID, c.env, c.stack, c.container)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("DeliveredTo(%+v) = %v, want %v", c, got, c.want)
		}
	}
}

// TestViewableLeakSecretsHonoursFolderGrants: a finding's secret is named only to a reader who may
// view it, role and folder grant both.
func TestViewableLeakSecretsHonoursFolderGrants(t *testing.T) {
	authz := roleAuthz{
		perms: map[string][]rbac.Permission{"user1": everything, "user2": everything, "admin": everything},
		roles: map[string][]string{"user2": {"r-dev"}},
	}
	svc, database := folderFixture(t, authz)
	open := insertSecret(t, svc, database, "OPEN_KEY", "")
	locked := insertSecret(t, svc, database, "OPS_KEY", "ops")
	ctx := context.Background()

	got, err := svc.ViewableLeakSecrets(ctx, "user2", []string{open.ID, locked.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got[open.ID]; !ok {
		t.Error("an unfoldered secret was hidden")
	}
	if _, ok := got[locked.ID]; ok {
		t.Error("a secret in a folder user2 holds no grant on was named")
	}
	all, err := svc.LeakSecrets(ctx, []string{open.ID, locked.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !all[locked.ID].Restricted || all[open.ID].Restricted {
		t.Errorf("restricted flags = %v / %v", all[locked.ID].Restricted, all[open.ID].Restricted)
	}
	denied := roleAuthz{perms: map[string][]rbac.Permission{}}
	svc.auth = denied
	got, err = svc.ViewableLeakSecrets(ctx, "user2", []string{open.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Error("a reader without secrets.view was told a secret's name")
	}
}
