// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func integrationFacetSnapshot() *Snapshot {
	snap := dockerSnapshot()
	for _, k := range []string{srcStatusPages, srcBuildRuns, srcMaintenance, srcStackGitBackups} {
		snap.Sources = append(snap.Sources, SourceStatus{Key: k, OK: true})
	}
	up := 99.5
	snap.Integrations = integrationsData{
		StatusPages: []statusPageUptimeRow{
			{Page: "Public", Component: "API", State: "operational", Uptime: &up},
			{Page: "Public", Component: "Web", State: "outage"},
			{Page: "Public", Component: "Mail", State: "degraded"},
		},
		BuildRuns: []buildRunRow{
			{Definition: "web", Status: "failed", StartedAt: "2026-09-01T10:00:00Z"},
			{Definition: "web", Status: "succeeded", StartedAt: "2026-09-02T10:00:00Z", Ref: "main", Commit: "abc"},
			{Definition: "api", Status: "failed", StartedAt: "2026-09-02T09:00:00Z"},
		},
		Maintenance: []maintenanceRow{
			{Environment: "prod", StartedAt: "2026-09-03T01:00:00Z", Reason: "kernel"},
			{Environment: "lab", StartedAt: "2026-08-03T01:00:00Z", EndedAt: "2026-08-03T02:00:00Z"},
		},
		StackBackups: []stackBackupRow{
			{Plan: "nightly", Branch: "main", Enabled: true, LastStatus: "success", LastRunAt: "2026-09-03T02:00:00Z", LastCommit: "abc123"},
			{Plan: "failing", Enabled: true, LastStatus: "failed"},
			{Plan: "off", Enabled: false, LastStatus: "success", LastRunAt: "2026-09-03T02:00:00Z"},
		},
	}
	return snap
}

func TestHealthFacetCarriesHostFeatures(t *testing.T) {
	withFacetHost(t, nil)
	snap := integrationFacetSnapshot()
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetHealth}, plugin.ReportFacetRequest{}, false)
	d := snap.facet(plugin.ReportFacetHealth)

	pages := d.platform(facetPlatformStatusPages)
	if pages == nil || !pages.OK || !pages.Supplemental || len(pages.Result.Health) != 3 {
		t.Fatalf("status pages = %+v", pages)
	}
	got := map[string]string{}
	for _, h := range pages.Result.Health {
		got[h.Name] = h.Status
		if h.Platform != facetPlatformStatusPages {
			t.Fatalf("row not stamped: %+v", h)
		}
	}
	if got["API"] != "up" || got["Web"] != "down" || got["Mail"] != "degraded" {
		t.Fatalf("states = %v", got)
	}
	if !strings.Contains(pages.Result.Health[0].Detail, "99") {
		t.Fatalf("uptime missing from detail: %+v", pages.Result.Health[0])
	}

	builds := d.platform(facetPlatformBuilds)
	if builds == nil || len(builds.Result.Health) != 2 {
		t.Fatalf("one row per definition: %+v", builds)
	}
	byName := map[string]string{}
	for _, h := range builds.Result.Health {
		byName[h.Name] = h.Status
	}
	if byName["web"] != "up" || byName["api"] != "down" {
		t.Fatalf("the latest run decides: %v", byName)
	}

	maint := d.platform(facetPlatformMaintenance)
	if maint == nil || len(maint.Result.Health) != 1 || maint.Result.Health[0].Name != "prod" || maint.Result.Health[0].Status != "degraded" {
		t.Fatalf("only the open window is a current state: %+v", maint)
	}
}

func TestProtectionFacetCarriesGitBackupPlans(t *testing.T) {
	withFacetHost(t, nil)
	snap := integrationFacetSnapshot()
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetProtection}, plugin.ReportFacetRequest{}, false)
	p := snap.facet(plugin.ReportFacetProtection).platform(facetPlatformGitBackup)
	if p == nil || !p.OK || len(p.Result.Protection) != 3 {
		t.Fatalf("git backup = %+v", p)
	}
	by := map[string]plugin.ReportProtectionRow{}
	for _, r := range p.Result.Protection {
		by[r.Name] = r
	}
	if !by["nightly"].Protected || !by["nightly"].OffHost || by["nightly"].LastGood.IsZero() {
		t.Fatalf("nightly = %+v", by["nightly"])
	}
	if by["failing"].Protected || !by["failing"].LastGood.IsZero() {
		t.Fatalf("a failed last run is not protected and has no last good: %+v", by["failing"])
	}
	if by["off"].Protected || by["off"].Note != "plan disabled" {
		t.Fatalf("a disabled plan is not protection: %+v", by["off"])
	}
}

func TestHostFeaturePlatformsNeverMoveTheHeadlineKPI(t *testing.T) {
	withFacetHost(t, nil)
	snap := integrationFacetSnapshot()
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetHealth, plugin.ReportFacetProtection}, plugin.ReportFacetRequest{}, false)
	k, ok := facetKPI(snap.facet(plugin.ReportFacetProtection), plugin.ReportFacetProtection)
	if !ok || !strings.Contains(k.Hint, "1 of 3") {
		t.Fatalf("Protected counts Docker containers only (1 of 3): %+v", k)
	}
	k, ok = facetKPI(snap.facet(plugin.ReportFacetHealth), plugin.ReportFacetHealth)
	if !ok || !strings.HasPrefix(k.Hint, "1 down") {
		t.Fatalf("Up now counts the one unhealthy container, not the failing build or the outage: %+v", k)
	}
}

func TestHostFeaturePlatformWithoutItsSourceIsNotOK(t *testing.T) {
	withFacetHost(t, nil)
	snap := dockerSnapshot()
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcStatusPages, OK: false, Note: "permission denied"})
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetHealth}, plugin.ReportFacetRequest{}, false)
	p := snap.facet(plugin.ReportFacetHealth).platform(facetPlatformStatusPages)
	if p == nil || p.OK || !strings.Contains(p.Note, "denied") || len(p.Result.Health) != 0 {
		t.Fatalf("a refused source is withheld, not empty: %+v", p)
	}
}

func TestNarrowedReportsSkipHostFeaturePlatforms(t *testing.T) {
	withFacetHost(t, nil)
	snap := integrationFacetSnapshot()
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetHealth}, plugin.ReportFacetRequest{}, true)
	if snap.facet(plugin.ReportFacetHealth).platform(facetPlatformBuilds) != nil {
		t.Fatal("a one-object report must not list the estate's builds")
	}
}

func TestFacetsCollectTheHostFeatureSourcesAndOfferThemToTheAdHocPlanner(t *testing.T) {
	got := withFacetSources(nil, []string{plugin.ReportFacetHealth, plugin.ReportFacetProtection})
	for _, want := range []string{srcStatusPages, srcBuildRuns, srcMaintenance, srcStackGitBackups} {
		if !contains(got, want) {
			t.Errorf("a facet report must collect %s, got %v", want, got)
		}
	}
	keys := map[string]bool{}
	for _, d := range facetSourceCatalog() {
		keys[d.Key] = true
	}
	for _, want := range []string{facetSourceKey(plugin.ReportFacetHealth, facetPlatformStatusPages), facetSourceKey(plugin.ReportFacetProtection, facetPlatformGitBackup)} {
		if !keys[want] {
			t.Errorf("the planner is not offered %s", want)
		}
	}
	snap := integrationFacetSnapshot()
	withFacetHost(t, nil)
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetHealth}, plugin.ReportFacetRequest{}, false)
	rows, ok := projectFacet(snap, plugin.ReportFacetHealth, facetPlatformStatusPages, 10).([]map[string]any)
	if !ok || len(rows) != 3 || rows[0]["platform"] != facetPlatformStatusPages {
		t.Fatalf("ad-hoc projection = %v", rows)
	}
}
