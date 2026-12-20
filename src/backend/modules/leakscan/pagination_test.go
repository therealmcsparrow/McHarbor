// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"fmt"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// seedFindings inserts n open findings in envID for secretID, newest first by index offset.
func (f *fixture) seedFindings(t *testing.T, secretID, envID string, n, stampBase int) {
	t.Helper()
	tx, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%s-%05d", envID, i)
		stamp := fmt.Sprintf("2026-01-01T00:%02d:%02d.%03dZ", (stampBase+i)/60000%60, (stampBase+i)/1000%60, (stampBase+i)%1000)
		if _, err := tx.Exec(`INSERT INTO leak_findings (id, dedupe_key, secret_id, secret_version, variant, kind, environment_id, class, status,
			first_seen, last_seen, created_at, updated_at) VALUES (?, ?, ?, 1, 'raw', 'stack_env', ?, 'leak', 'open', ?, ?, ?, ?)`,
			id, id, secretID, envID, stamp, stamp, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// TestFindingsReachRowsPastTheOldCap: a reader whose only environment holds the oldest findings
// still sees them when 1100 newer findings elsewhere would have filled the old 1000-row cap, and
// the total and later pages count past 1000.
func TestFindingsReachRowsPastTheOldCap(t *testing.T) {
	authz := permAuthz{
		perms: map[string][]rbac.Permission{"admin": allKeys, "viewer": {rbac.PermSecretsView, PermLeakscanView}},
		envs:  map[string][]string{"viewer": {"envA"}},
	}
	f := newFixture(t, authz)
	sec := f.secret(t, "API_KEY", leakValue)
	f.seedFindings(t, sec.ID, "envA", 3, 0)
	f.seedFindings(t, sec.ID, "envB", 1100, 10000)
	ctx := context.Background()

	page, err := f.svc.Findings(ctx, "viewer", FindingFilter{}, 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("viewer with only the oldest rows sees total %d / %d items, want 3", page.Total, len(page.Items))
	}
	last, err := f.svc.Findings(ctx, "admin", FindingFilter{}, 3, 500)
	if err != nil {
		t.Fatal(err)
	}
	if last.Total != 1103 || len(last.Items) != 103 {
		t.Fatalf("admin page 3 = total %d, %d items, want 1103 and 103", last.Total, len(last.Items))
	}
}

// TestOpenFindingsReadsPastTheCap: the alert reader returns every open finding, not the first 1000.
func TestOpenFindingsReadsPastTheCap(t *testing.T) {
	f := newFixture(t, permAuthz{})
	sec := f.secret(t, "API_KEY", leakValue)
	f.seedFindings(t, sec.ID, "envA", 1100, 0)
	open, err := f.svc.OpenFindings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1100 {
		t.Fatalf("OpenFindings returned %d findings, want 1100", len(open))
	}
	seen := map[string]bool{}
	for _, o := range open {
		if seen[o.ID] {
			t.Fatalf("finding %s returned twice across batches", o.ID)
		}
		seen[o.ID] = true
	}
}
