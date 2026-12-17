// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"time"
)

// seedVuln is one finding of a seeded scan: id, package, severity and the version that fixes it ("" when none).
type seedVuln struct{ id, pkg, severity, fixed string }

// seedScan inserts a completed scan with the given findings and its stored counts, and returns the scan id.
func seedScan(t *testing.T, database *sql.DB, id, image, env string, completed time.Time, vulns ...seedVuln) string {
	t.Helper()
	counts := map[string]int{}
	for _, v := range vulns {
		counts[v.severity]++
	}
	stamp := completed.UTC().Format(time.RFC3339)
	if _, err := database.Exec(
		`INSERT INTO scans (id, image_ref, scanner, status, severity, total_vulns, critical_count, high_count, medium_count, low_count,
		 environment_id, started_at, completed_at, created_at, updated_at) VALUES (?, ?, 'trivy', 'completed', 'high', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, image, len(vulns), counts["critical"], counts["high"], counts["medium"], counts["low"], env, stamp, stamp, stamp, stamp); err != nil {
		t.Fatalf("seeding scan %s: %v", id, err)
	}
	for i, v := range vulns {
		if _, err := database.Exec(
			`INSERT INTO scan_vulnerabilities (id, scan_id, vuln_id, pkg_name, pkg_version, fixed_version, severity, title, description, url)
			 VALUES (?, ?, ?, ?, '1.0.0', ?, ?, 'a title', 'a description', 'https://example.test/'||?)`,
			id+"-v"+string(rune('a'+i)), id, v.id, v.pkg, v.fixed, v.severity, v.id); err != nil {
			t.Fatalf("seeding vulnerability %s: %v", v.id, err)
		}
	}
	return id
}

func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	database := migratedScansDB(t)
	return NewService(database, nil, slog.New(slog.NewTextHandler(io.Discard, nil))), database
}

func boolPtr(b bool) *bool { return &b }

func ids(vs []Vulnerability) map[string]bool {
	out := map[string]bool{}
	for _, v := range vs {
		out[v.VulnID] = true
	}
	return out
}

func TestListVulnerabilitiesFixableFilter(t *testing.T) {
	svc, database := newTestService(t)
	seedScan(t, database, "s1", "app:1", "env-a", time.Now(),
		seedVuln{"CVE-1", "openssl", "critical", "3.0.12"},
		seedVuln{"CVE-2", "zlib", "high", ""},
		seedVuln{"CVE-3", "curl", "medium", "8.5.0"})
	ctx := context.Background()

	cases := []struct {
		name    string
		fixable *bool
		want    []string
	}{
		{"absent returns everything", nil, []string{"CVE-1", "CVE-2", "CVE-3"}},
		{"true keeps what has a fix", boolPtr(true), []string{"CVE-1", "CVE-3"}},
		{"false keeps what has none", boolPtr(false), []string{"CVE-2"}},
	}
	for _, c := range cases {
		items, total, err := svc.ListVulnerabilities(ctx, "s1", 1, 50, c.fixable)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if int(total) != len(c.want) || len(items) != len(c.want) {
			t.Fatalf("%s: got total %d and %d rows, want %d", c.name, total, len(items), len(c.want))
		}
		got := ids(items)
		for _, w := range c.want {
			if !got[w] {
				t.Errorf("%s: %s is missing from %v", c.name, w, got)
			}
		}
	}
}

func TestSummaryFixableTakesTheSeverityCountsWithIt(t *testing.T) {
	svc, database := newTestService(t)
	seedScan(t, database, "s1", "app:1", "env-a", time.Now(),
		seedVuln{"CVE-1", "openssl", "critical", "3.0.12"},
		seedVuln{"CVE-2", "zlib", "high", ""},
		seedVuln{"CVE-3", "curl", "high", "8.5.0"})
	ctx := context.Background()

	all, err := svc.Summary(ctx, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if all.Critical != 1 || all.High != 2 {
		t.Fatalf("unfiltered summary = %+v, want 1 critical and 2 high", all)
	}
	fixable, err := svc.Summary(ctx, "", boolPtr(true))
	if err != nil {
		t.Fatal(err)
	}
	if fixable.Critical != 1 || fixable.High != 1 || fixable.NeedsReview != 1 {
		t.Fatalf("fixable summary = %+v, want 1 critical, 1 high, 1 image to review", fixable)
	}
	unfixable, err := svc.Summary(ctx, "", boolPtr(false))
	if err != nil {
		t.Fatal(err)
	}
	if unfixable.Critical != 0 || unfixable.High != 1 {
		t.Fatalf("unfixable summary = %+v, want 0 critical and 1 high", unfixable)
	}
}

func TestListScansFixableRecountsAndDropsScansWithNoMatch(t *testing.T) {
	svc, database := newTestService(t)
	now := time.Now()
	seedScan(t, database, "mixed", "app:1", "env-a", now,
		seedVuln{"CVE-1", "openssl", "critical", "3.0.12"},
		seedVuln{"CVE-2", "zlib", "high", ""})
	seedScan(t, database, "nofix", "app:2", "env-a", now, seedVuln{"CVE-3", "curl", "high", ""})
	ctx := context.Background()

	items, total, err := svc.List(ctx, "", 1, 50, "", "", boolPtr(true))
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != "mixed" {
		t.Fatalf("fixable=true listed %d scans (%+v), want only the mixed one", total, items)
	}
	if items[0].TotalVulns != 1 || items[0].CriticalCount != 1 || items[0].HighCount != 0 {
		t.Fatalf("counts were not recomputed over the fixable findings: %+v", items[0])
	}

	all, total, err := svc.List(ctx, "", 1, 50, "", "", nil)
	if err != nil || total != 2 || len(all) != 2 {
		t.Fatalf("an absent filter must list both scans: %d, %v", total, err)
	}
}
