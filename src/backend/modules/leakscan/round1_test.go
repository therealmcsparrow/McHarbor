// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"errors"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func (f *fixture) runStatus(t *testing.T, id string) string {
	t.Helper()
	var status string
	if err := f.db.QueryRow("SELECT status FROM leak_scan_runs WHERE id = ?", id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

// TestRunNowOnAFollowerQueuesForTheLeader: a follower never runs a scan (no backfill, no source
// read): its request waits queued until the leader drains it.
func TestRunNowOnAFollowerQueuesForTheLeader(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.secret(t, "API_KEY", leakValue)
	var calls []string
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindStackEnv, calls: &calls}}
	leader := false
	f.scanner.leader = func(context.Context) bool { return leader }
	ctx := context.Background()

	id, err := f.scanner.Request(ctx, "manual", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if runs := f.scanner.Drain(ctx); len(runs) != 0 || len(calls) != 0 {
		t.Fatalf("a follower ran a scan: runs %v, sources %v", runs, calls)
	}
	if _, err := f.scanner.RunNow(ctx, "manual", "admin"); !errors.Is(err, ErrNotLeader) {
		t.Fatalf("RunNow on a follower = %v", err)
	}
	if got := f.runStatus(t, id); got != RunQueued {
		t.Fatalf("the follower's request is %s, want queued", got)
	}
	again, err := f.scanner.Request(ctx, "manual", "admin")
	if err != nil || again != id {
		t.Fatalf("a second request queued another run: %s vs %s (%v)", again, id, err)
	}

	leader = true
	if runs := f.scanner.Drain(ctx); len(runs) != 1 || runs[0].ID != id {
		t.Fatalf("the leader drained %v", runs)
	}
	if got := f.runStatus(t, id); got != RunDone || len(calls) != 1 {
		t.Fatalf("after the leader drained: status %s, sources %v", got, calls)
	}
}

// TestRunsNeverOverlap: while a run is alive no other can be claimed; a run whose node stopped
// sending heartbeats no longer blocks.
func TestRunsNeverOverlap(t *testing.T) {
	f := newFixture(t, permAuthz{})
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := f.db.Exec(`INSERT INTO leak_scan_runs (id, trigger_kind, started_at, status, created_at, updated_at)
		VALUES ('live', 'manual', ?, 'running', ?, ?)`, now, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.scanner.RunNow(ctx, "manual", "admin"); !errors.Is(err, ErrRunning) {
		t.Fatalf("a second run started while one is alive: %v", err)
	}
	old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if _, err := f.db.Exec("UPDATE leak_scan_runs SET updated_at = ? WHERE id = 'live'", old); err != nil {
		t.Fatal(err)
	}
	run, err := f.scanner.Drain(ctx), error(nil)
	if err != nil || len(run) != 1 {
		t.Fatalf("a stale run still blocks: %v", run)
	}
}

// TestScheduledTickOnAFollowerDoesNothing: the cron fires only on the leader.
func TestScheduledTickOnAFollowerDoesNothing(t *testing.T) {
	f := newFixture(t, permAuthz{})
	var calls []string
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindStackEnv, calls: &calls}}
	if err := f.store.SetCron(context.Background(), "* * * * *"); err != nil {
		t.Fatal(err)
	}
	f.scanner.leader = func(context.Context) bool { return false }
	s := &scheduler{store: f.store, scanner: f.scanner, logger: f.scanner.logger}
	s.tick(context.Background(), time.Now())
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM leak_scan_runs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 || len(calls) != 0 {
		t.Fatalf("a follower's tick queued %d runs and read %v", n, calls)
	}
	f.scanner.leader = func(context.Context) bool { return true }
	s.tick(context.Background(), time.Now())
	if len(calls) != 1 {
		t.Fatalf("the leader's tick did not run the scheduled scan: %v", calls)
	}
}

// TestDeliveredFindingsNeverNotify: a run that only opens delivered findings posts nothing; a leak
// does, and old values alone are counted apart (they notify at the lower severity).
func TestDeliveredFindingsNeverNotify(t *testing.T) {
	f := newFixture(t, permAuthz{})
	sec := f.secret(t, "DB_PASS", leakValue)
	if _, err := f.db.Exec(`INSERT INTO secret_references (id, secret_id, resource_type, resource_id, resource_name, environment_id, field, ref_key)
		VALUES ('r1', ?, 'stack', 'stk1', 'shop', 'envA', 'DB_PASSWORD', 'k1')`, sec.ID); err != nil {
		t.Fatal(err)
	}
	var notices [][2]int
	f.scanner.onNew = func(_ context.Context, leaks, old int) { notices = append(notices, [2]int{leaks, old}) }
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindContainerEnv, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "container", ResourceID: "db", ResourceName: "db", Location: "POSTGRES_PASSWORD", Field: "POSTGRES_PASSWORD", Stack: "shop", Text: []byte(leakValue)},
	}}}
	f.run(t)
	if len(notices) != 0 {
		t.Fatalf("a delivered finding notified: %v", notices)
	}
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindBuildLogs, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "build_run", ResourceID: "b", ResourceName: "b", Location: "log", History: true, Text: []byte(leakValue)},
	}}}
	f.run(t)
	if len(notices) != 1 || notices[0] != [2]int{1, 0} {
		t.Fatalf("a leak notified %v", notices)
	}
}

// TestNoticeSeverity: a new leak posts at warning; old values alone at info; nothing posts nothing.
func TestNoticeSeverity(t *testing.T) {
	f := newFixture(t, permAuthz{})
	ctx := context.Background()
	f.svc.notifyNew(ctx, 0, 0)
	f.svc.notifyNew(ctx, 0, 2)
	f.svc.notifyNew(ctx, 1, 2)
	rows, err := f.db.Query("SELECT level FROM in_app_notifications ORDER BY created_at, rowid")
	if err != nil {
		t.Fatal(err)
	}
	var levels []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			t.Fatal(err)
		}
		levels = append(levels, l)
	}
	closeRows(rows)
	if len(levels) != 2 || levels[0] != "info" || levels[1] != "warning" {
		t.Fatalf("notice levels = %v, want [info warning]", levels)
	}
}

// TestDisabledEnvironmentFindingsDoNotResolve: switching a source off for an environment leaves
// that environment's findings as they were; only environments actually read resolve.
func TestDisabledEnvironmentFindingsDoNotResolve(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.secret(t, "API_KEY", leakValue)
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindStackEnv, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "a", ResourceName: "a", Location: "K", Text: []byte(leakValue)},
		{EnvironmentID: "envB", ResourceType: "stack", ResourceID: "b", ResourceName: "b", Location: "K", Text: []byte(leakValue)},
	}}}
	f.run(t)
	if err := f.store.ReplaceSources(context.Background(), []SourceSetting{{Kind: leakscanc.KindStackEnv, EnvironmentID: "envB", Enabled: false}}); err != nil {
		t.Fatal(err)
	}
	f.store.now = func() time.Time { return time.Now().Add(2 * time.Second) }
	// envA is read and its literal is gone; envB is switched off.
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindStackEnv, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "other", ResourceName: "other", Location: "K", Text: []byte("nothing here")},
		{EnvironmentID: "envB", ResourceType: "stack", ResourceID: "b", ResourceName: "b", Location: "K", Text: []byte("unread")},
	}}}
	f.run(t)
	for _, fd := range f.findings(t, FindingFilter{}) {
		want := StatusResolved
		if fd.EnvironmentID == "envB" {
			want = StatusOpen
		}
		if fd.Status != want {
			t.Errorf("%s finding is %s, want %s", fd.EnvironmentID, fd.Status, want)
		}
	}
}

// TestExternalCopyFindingIsNamedAndGated: a copy's hit becomes a leak finding named by its
// reference, visible only with secrets.view at the source's environment.
func TestExternalCopyFindingIsNamedAndGated(t *testing.T) {
	f := newFixture(t, permAuthz{perms: map[string][]rbac.Permission{"outsider": {PermLeakscanView}}})
	ctx := context.Background()
	if _, err := f.db.Exec(`INSERT INTO secret_sources (id, name, provider_type, environment_id, credentials_secret_id, mode, created_at, updated_at)
		VALUES ('src1', 'vault', 'hashicorp', 'envA', 'c', 'copy', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	const value = "copied-External-Value-9"
	if err := f.vault.WriteCopyLeakPrints(ctx, "src1", "envA", "ext://vault/db#pw", value); err != nil {
		t.Fatal(err)
	}
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindCompose, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "s", ResourceName: "shop", Location: "compose.yml", Text: []byte("PW: " + value)},
	}}}
	f.run(t)
	page, err := f.svc.Findings(ctx, "admin", FindingFilter{}, 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].SecretName != "ext://vault/db#pw" || page.Items[0].Class != ClassLeak || page.Items[0].SecretID != "" {
		t.Fatalf("copy finding = %+v", page.Items)
	}
	outsider, err := f.svc.Findings(ctx, "outsider", FindingFilter{}, 1, 25)
	if err != nil || outsider.Total != 0 {
		t.Fatalf("a reader without secrets.view sees the copy finding: %+v %v", outsider, err)
	}
}
