// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"strings"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
)

func (f *fixture) addCopySource(t *testing.T) {
	t.Helper()
	if _, err := f.db.Exec(`INSERT INTO secret_sources (id, name, provider_type, environment_id, credentials_secret_id, mode, created_at, updated_at)
		VALUES ('src1', 'vault', 'hashicorp', 'envA', 'c', 'copy', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
}

// TestAcknowledgedCopyFindingResolvesWithANoteWhenItsSourceIsRemoved: the acknowledgement (who, why)
// is kept, the reason gains "source removed", and the finding stays visible to a viewer.
func TestAcknowledgedCopyFindingResolvesWithANoteWhenItsSourceIsRemoved(t *testing.T) {
	f := newFixture(t, permAuthz{})
	ctx := context.Background()
	f.addCopySource(t)
	const acked = "copied-External-Value-A1"
	if err := f.vault.WriteCopyLeakPrints(ctx, "src1", "envA", "ext://vault/a#k", acked); err != nil {
		t.Fatal(err)
	}
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindCompose, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "s", ResourceName: "shop", Location: "compose.yml", Text: []byte("A: " + acked)},
	}}}
	f.run(t)
	all := f.findings(t, FindingFilter{})
	if len(all) != 1 {
		t.Fatalf("findings = %+v", all)
	}
	if _, err := f.svc.Acknowledge(ctx, "admin", all[0].ID, "accepted for now"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("DELETE FROM secret_sources WHERE id = 'src1'"); err != nil {
		t.Fatal(err)
	}
	f.sources = nil
	f.run(t)
	got := f.findings(t, FindingFilter{})
	if len(got) != 1 || got[0].Status != StatusResolved || got[0].AckBy != "admin" || !strings.Contains(got[0].AckReason, "accepted for now") || !strings.Contains(got[0].AckReason, "source removed") {
		t.Fatalf("acknowledged copy finding after its source went = %+v", got)
	}
	page, err := f.svc.Findings(ctx, "admin", FindingFilter{Status: StatusResolved}, 1, 25)
	if err != nil || page.Total != 1 {
		t.Fatalf("the finding is hidden once its source is gone: %+v %v", page, err)
	}
}

// TestCopyBackfillSetsAsideACopyThatWillNotOpen: one unopenable copy does not keep the backfill
// walking; the rest are fingerprinted, a retry marker is written, and the next run leaves it be.
func TestCopyBackfillSetsAsideACopyThatWillNotOpen(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.addCopySource(t)
	good, err := f.enc.Encrypt("old-Copy-Value-77-abc")
	if err != nil {
		t.Fatal(err)
	}
	for ref, v := range map[string]string{"ext://vault/good#k": good, "ext://vault/bad#k": good[:len(good)-8] + "AAAAAAAA"} {
		if _, err := f.db.Exec("INSERT INTO secret_source_copies (source_id, ref, value, synced_at) VALUES ('src1', ?, ?, 'x')", ref, v); err != nil {
			t.Fatal(err)
		}
	}
	first := f.run(t)
	marker := f.store.Cursor(context.Background(), copyBackfillKind, copyBackfillKey)
	if !strings.HasPrefix(marker, copyBackfillRetryPrefix) {
		t.Fatalf("marker after an unopenable copy = %q, want a retry marker", marker)
	}
	if len(first.Failed) == 0 {
		t.Fatalf("the first run did not name the unopenable copy: %+v", first)
	}
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM secret_copy_leak_prints WHERE ref = 'ext://vault/good#k' AND variant <> 'unopenable'").Scan(&n); err != nil || n == 0 {
		t.Fatalf("the openable copy has %d prints (%v)", n, err)
	}
	second := f.run(t)
	if len(second.Failed) != 0 {
		t.Fatalf("the second run walked the unopenable copy again: %+v", second)
	}
}

// TestExistingCopiesAreFingerprintedOnceByTheLeader: a copy stored before copies were printed is
// found by the first scan, and the backfill is marked so a later run does not repeat it.
func TestExistingCopiesAreFingerprintedOnceByTheLeader(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.addCopySource(t)
	const value = "old-Copy-Value-77-abc"
	sealed, err := f.enc.Encrypt(value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("INSERT INTO secret_source_copies (source_id, ref, value, synced_at) VALUES ('src1', 'ext://vault/old#k', ?, 'x')", sealed); err != nil {
		t.Fatal(err)
	}
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindCompose, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "s", ResourceName: "shop", Location: "compose.yml", Text: []byte("PW: " + value)},
	}}}
	f.run(t)
	if got := f.findings(t, FindingFilter{}); len(got) != 1 || got[0].ExternalRef != "ext://vault/old#k" {
		t.Fatalf("an earlier copy was not fingerprinted: %+v", got)
	}
	if f.store.Cursor(context.Background(), copyBackfillKind, copyBackfillKey) == "" {
		t.Fatal("the backfill left no marker")
	}
	if _, err := f.db.Exec("DELETE FROM secret_copy_leak_prints"); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM secret_copy_leak_prints").Scan(&n); err != nil || n != 0 {
		t.Fatalf("a marked backfill ran again: %d prints (%v)", n, err)
	}
}

// TestCopyBackfillIsLeaderOnly: a node that is not the leader never opens a copy.
func TestCopyBackfillIsLeaderOnly(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.addCopySource(t)
	sealed, err := f.enc.Encrypt("old-Copy-Value-77-abc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("INSERT INTO secret_source_copies (source_id, ref, value, synced_at) VALUES ('src1', 'ext://vault/old#k', ?, 'x')", sealed); err != nil {
		t.Fatal(err)
	}
	f.scanner.leader = func(context.Context) bool { return false }
	f.scanner.Execute(context.Background(), "follower", f.store.now())
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM secret_copy_leak_prints").Scan(&n); err != nil || n != 0 {
		t.Fatalf("a follower fingerprinted copies: %d (%v)", n, err)
	}
}

// TestCopyBackfillRetryGate: a retry marker is honoured for a day, then the copies that did not open
// are tried again; a plain marker is final.
func TestCopyBackfillRetryGate(t *testing.T) {
	f := newFixture(t, permAuthz{})
	ctx := context.Background()
	at := func(ago time.Duration) string { return time.Now().UTC().Add(-ago).Format(time.RFC3339) }
	for _, c := range []struct {
		marker  string
		pending bool
	}{
		{"", true},
		{copyBackfillRetryPrefix + at(time.Hour), false},
		{copyBackfillRetryPrefix + at(25*time.Hour), true},
		{at(48 * time.Hour), false},
	} {
		if err := f.store.SetCursor(ctx, copyBackfillKind, copyBackfillKey, c.marker); err != nil {
			t.Fatal(err)
		}
		if got := f.scanner.copyBackfillPending(ctx); got != c.pending {
			t.Errorf("marker %q: pending = %v, want %v", c.marker, got, c.pending)
		}
	}
}

// TestCopyBackfillRetriesAnUnopenableCopyAfterADay: once the retry interval has passed, a copy that
// now opens is fingerprinted and the marker becomes final.
func TestCopyBackfillRetriesAnUnopenableCopyAfterADay(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.addCopySource(t)
	ctx := context.Background()
	good, err := f.enc.Encrypt("old-Copy-Value-77-abc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("INSERT INTO secret_source_copies (source_id, ref, value, synced_at) VALUES ('src1', 'ext://vault/bad#k', ?, 'x')", good[:len(good)-8]+"AAAAAAAA"); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if !strings.HasPrefix(f.store.Cursor(ctx, copyBackfillKind, copyBackfillKey), copyBackfillRetryPrefix) {
		t.Fatal("no retry marker after an unopenable copy")
	}
	// The copy is repaired (re-synced), and a day passes.
	if _, err := f.db.Exec("UPDATE secret_source_copies SET value = ?", good); err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().Add(-25 * time.Hour).Format(time.RFC3339)
	if _, err := f.db.Exec("UPDATE secret_copy_leak_prints SET updated_at = ?", old); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetCursor(ctx, copyBackfillKind, copyBackfillKey, copyBackfillRetryPrefix+old); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM secret_copy_leak_prints WHERE variant <> 'unopenable'").Scan(&n); err != nil || n == 0 {
		t.Fatalf("the repaired copy was not retried: %d prints (%v)", n, err)
	}
	if m := f.store.Cursor(ctx, copyBackfillKind, copyBackfillKey); strings.HasPrefix(m, copyBackfillRetryPrefix) {
		t.Fatalf("marker after a clean retry = %q, want final", m)
	}
}
