// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"regexp"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// sameTableSubquery matches a subquery that reads leak_scan_runs directly inside the UPDATE of
// leak_scan_runs, which MySQL refuses with error 1093.
var sameTableSubquery = regexp.MustCompile(`(?is)EXISTS\s*\(\s*SELECT[^()]*FROM\s+leak_scan_runs`)

// TestClaimRunAvoidsTheSameTableSubquery pins the claim's shape: the live-run guard reads the table
// through a derived table, the form MySQL accepts in an UPDATE of that table.
func TestClaimRunAvoidsTheSameTableSubquery(t *testing.T) {
	if sameTableSubquery.MatchString(claimRunSQL) {
		t.Fatalf("the claim reads leak_scan_runs directly in a subquery of its own UPDATE (MySQL error 1093):\n%s", claimRunSQL)
	}
	if !regexp.MustCompile(`(?is)FROM\s*\(\s*SELECT[^()]*FROM\s+leak_scan_runs[^()]*\)\s*AS\s+\w+`).MatchString(claimRunSQL) {
		t.Fatalf("the claim no longer guards through a derived table:\n%s", claimRunSQL)
	}
}

// TestDrainClosesAStaleRun: a run left running by a node that died is closed as failed the next time
// the leader drains, without waiting for a restart.
func TestDrainClosesAStaleRun(t *testing.T) {
	f := newFixture(t, permAuthz{})
	old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if _, err := f.db.Exec(`INSERT INTO leak_scan_runs (id, trigger_kind, started_at, status, created_at, updated_at)
		VALUES ('dead', 'schedule', ?, 'running', ?, ?)`, old, old, old); err != nil {
		t.Fatal(err)
	}
	f.scanner.Drain(context.Background())
	if got := f.runStatus(t, "dead"); got != RunFailed {
		t.Fatalf("a dead node's run is %s after a drain, want failed", got)
	}
}

// quietSource emits nothing for a while, as a source does when inspects time out over an agent.
type quietSource struct{ wait time.Duration }

func (quietSource) Kind() string { return leakscanc.KindContainerEnv }

func (q quietSource) Scan(ctx context.Context, _ leakscanc.Scope, _ func(leakscanc.Chunk) error) error {
	select {
	case <-time.After(q.wait):
	case <-ctx.Done():
	}
	return nil
}

// TestQuietSourceKeepsTheRunAlive: the heartbeat ticks while a source emits nothing.
func TestQuietSourceKeepsTheRunAlive(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.scanner.beatEvery = 20 * time.Millisecond
	f.sources = []leakscanc.Source{quietSource{wait: 300 * time.Millisecond}}
	ctx := context.Background()
	id, err := f.scanner.Request(ctx, "manual", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.store.ClaimRun(ctx, id, "n"); err != nil || !ok {
		t.Fatalf("claim = %v %v", ok, err)
	}
	// Backdate the claim; only a heartbeat during the quiet source can bring it forward again.
	old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if _, err := f.db.Exec("UPDATE leak_scan_runs SET updated_at = ? WHERE id = ?", old, id); err != nil {
		t.Fatal(err)
	}
	var beatSeen bool
	done := make(chan struct{})
	go func() { //nolint:gocritic // test goroutine, joined through done
		defer close(done)
		deadline := time.Now().Add(250 * time.Millisecond)
		for time.Now().Before(deadline) {
			var updated string
			if err := f.db.QueryRow("SELECT updated_at FROM leak_scan_runs WHERE id = ?", id).Scan(&updated); err == nil && updated > old {
				beatSeen = true
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	f.scanner.Execute(ctx, id, time.Now())
	<-done
	if !beatSeen {
		t.Fatal("no heartbeat while the source was quiet")
	}
}

// TestCopyFindingResolvesWhenItsSourceGoes: a finding on an external copy whose source is deleted is
// resolved on the next run, so its alert clears; while the source only lost its copy, the finding
// stays visible to its readers until then.
func TestCopyFindingResolvesWhenItsSourceGoes(t *testing.T) {
	f := newFixture(t, permAuthz{perms: map[string][]rbac.Permission{"viewer": {rbac.PermSecretsView, PermLeakscanView}}})
	ctx := context.Background()
	if _, err := f.db.Exec(`INSERT INTO secret_sources (id, name, provider_type, environment_id, credentials_secret_id, mode, created_at, updated_at)
		VALUES ('src1', 'vault', 'hashicorp', 'envA', 'c', 'copy', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	const value = "copied-External-Value-9"
	if err := f.vault.WriteCopyLeakPrints(ctx, "src1", "envA", "ext://vault/db#pw", value); err != nil {
		t.Fatal(err)
	}
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindBuildLogs, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "build_run", ResourceID: "b", ResourceName: "b", Location: "log", History: true, Text: []byte(value)},
	}}}
	f.run(t)
	if open, err := f.svc.OpenFindings(ctx); err != nil || len(open) != 1 {
		t.Fatalf("open findings after the run = %v %v", open, err)
	}

	// Reconfigured: the copy and its prints are dropped, the source remains.
	if err := f.vault.ForgetCopyLeakPrints(ctx, "src1"); err != nil {
		t.Fatal(err)
	}
	page, err := f.svc.Findings(ctx, "viewer", FindingFilter{}, 1, 25)
	if err != nil || page.Total != 1 {
		t.Fatalf("a finding of a reconfigured source vanished before it resolved: %+v %v", page, err)
	}

	f.sources = nil
	f.run(t)
	if open, err := f.svc.OpenFindings(ctx); err != nil || len(open) != 0 {
		t.Fatalf("a finding whose copy is gone still alerts: %v %v", open, err)
	}
	if rows := f.findings(t, FindingFilter{Status: StatusResolved}); len(rows) != 1 {
		t.Fatalf("resolved findings = %+v", rows)
	}
}
