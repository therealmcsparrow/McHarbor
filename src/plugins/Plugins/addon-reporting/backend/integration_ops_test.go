// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func TestDebugLeftoversReadTheFleetRouteAndNameTheEnvironment(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/containers/debug-shell/leftovers": `{"success":true,"data":{"sessions":[
			{"sessionId":"s1","environmentId":"e1","containerId":"c1","containerName":"web","userId":"u1","busyboxDigest":"sha256:aa","expiresAt":"2026-09-02T00:00:00Z","createdAt":"2026-09-01T00:00:00Z","lastError":"exec failed"}]}}`,
		"/api/environments": `{"success":true,"data":[{"id":"e1","name":"prod"}]}`,
	})
	snap := runSource(t, api, srcDebugLeftovers, Period{})
	if st := sourceStatus(t, api, srcDebugLeftovers); !st.OK {
		t.Fatalf("not ok: %+v", st)
	}
	rows := snap.Integrations.DebugLeftovers
	if len(rows) != 1 || rows[0].Environment != "prod" || rows[0].Container != "web" || rows[0].LastError != "exec failed" {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcDebugLeftovers)
}

func TestDebugLeftoversAreUnavailableWithoutContainersView(t *testing.T) {
	api := hostStub(t, nil, "/api/containers/debug-shell/leftovers")
	runSource(t, api, srcDebugLeftovers, Period{})
	if st := sourceStatus(t, api, srcDebugLeftovers); st.OK || st.Note != noteDenied {
		t.Fatalf("status = %+v", st)
	}
}

func updateHistoryStub(t *testing.T) *hostAPI {
	return hostStub(t, map[string]string{
		"/api/updates": `{"success":true,"data":[{"id":"p1","name":"nightly"}]}`,
		"/api/updates/p1/history": `{"success":true,"data":{"items":[
			{"container":"web","oldImage":"a:1","newImage":"a:2","status":"success","executedAt":"2026-09-10T02:00:00Z","detail":{"envName":"prod","reason":"updated","trigger":"schedule"}},
			{"container":"db","status":"skipped","executedAt":"2026-09-11T02:00:00Z","detail":{"envName":"prod","reason":"cooldown"}},
			{"container":"old","status":"failure","executedAt":"2026-07-01T02:00:00Z"}],"total":3}}`,
	})
}

func TestUpdateHistoryIsReadPerPolicyAndTrimmedToThePeriod(t *testing.T) {
	api := updateHistoryStub(t)
	p := Period{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}
	snap := runSource(t, api, srcUpdateHistory, p)
	rows := snap.Integrations.UpdateHistory
	if len(rows) != 2 || rows[0].Container != "db" || rows[0].Reason != "cooldown" || rows[1].Policy != "nightly" || rows[1].Environment != "prod" {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcUpdateHistory)
}

func TestUpdatePostureCountsAppliedHeldBackAndFailedPerEnvironment(t *testing.T) {
	withFacetHost(t, nil)
	snap := dockerSnapshot()
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcUpdateHistory, OK: true})
	snap.Integrations.UpdateHistory = []updateHistoryOpRow{
		{Environment: "prod", Status: "success", ExecutedAt: "2026-09-10T02:00:00Z"},
		{Environment: "prod", Status: "skipped"},
		{Environment: "lab", Status: "success", ExecutedAt: "2026-09-10T02:00:00Z"},
		{Environment: "lab", Status: "failure"},
	}
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetProtection}, plugin.ReportFacetRequest{}, false)
	p := snap.facet(plugin.ReportFacetProtection).platform(facetPlatformUpdatePosture)
	if p == nil || !p.OK || len(p.Result.Protection) != 2 {
		t.Fatalf("posture = %+v", p)
	}
	by := map[string]plugin.ReportProtectionRow{}
	for _, r := range p.Result.Protection {
		by[r.Name] = r
	}
	if !by["prod"].Protected || !strings.Contains(by["prod"].Note, "1 held back") {
		t.Fatalf("prod = %+v", by["prod"])
	}
	if by["lab"].Protected || !strings.Contains(by["lab"].Note, "1 failed") {
		t.Fatalf("a failed update is not protected: %+v", by["lab"])
	}
	if k, ok := facetKPI(snap.facet(plugin.ReportFacetProtection), plugin.ReportFacetProtection); !ok || !strings.Contains(k.Hint, "1 of 3") {
		t.Fatalf("update posture must stay supplemental, Protected counts Docker containers only: %+v", k)
	}
}

func TestPreviewsKeepThoseAliveInThePeriodAndMeasureLifetime(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/gitops/previews": `{"success":true,"data":[
			{"prNumber":"7","pipelineId":"pl","status":"demolished","tornDownBy":"reaper","openedAt":"2026-09-10T00:00:00Z","closedAt":"2026-09-10T06:30:00Z","url":"https://p7.example"},
			{"prNumber":"1","pipelineId":"pl","status":"demolished","openedAt":"2026-06-01T00:00:00Z","closedAt":"2026-06-02T00:00:00Z"},
			{"prNumber":"9","pipelineId":"pl","status":"refused","openedAt":"2026-09-12T00:00:00Z"}]}`,
	})
	p := Period{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}
	snap := runSource(t, api, srcPreviews, p)
	rows := snap.Integrations.Previews
	if len(rows) != 2 || rows[0].PRNumber != "9" || rows[1].TornDownBy != "reaper" {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcPreviews)
	out := projectSource(snap, srcPreviews, 10).([]map[string]any)
	if out[1]["lifetime_hours"] != 6.5 || out[0]["lifetime_hours"] != nil {
		t.Fatalf("lifetime = %v / %v", out[1]["lifetime_hours"], out[0]["lifetime_hours"])
	}
}

func TestPromotionsAreReadPerPipeline(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/gitops/pipelines": `{"success":true,"data":[{"id":"pl1"}]}`,
		"/api/gitops/pipelines/pl1/promotions": `{"success":true,"data":{"items":[
			{"stageId":"st","commitSha":"0123456789abcdef0123","status":"failed","triggerKind":"manual","triggeredBy":"ann","environmentId":"e1","stackName":"web","lastError":"compose said no","createdAt":"2026-09-10T10:00:00Z"}],"total":1}}`,
	})
	snap := runSource(t, api, srcPromotions, Period{})
	rows := snap.Integrations.Promotions
	if len(rows) != 1 || rows[0].PipelineID != "pl1" || rows[0].CommitSHA != "0123456789ab" || rows[0].LastError != "compose said no" {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcPromotions)
}

func TestRunbookRunsProjectTheTrigger(t *testing.T) {
	snap := &Snapshot{RunbookRuns: []runbookRunRow{{RunbookName: "rb", StartedBy: "svc", Trigger: "schedule", Outcome: "escalated"}}}
	assertProjectsCatalogColumns(t, snap, srcRunbookRuns)
	rows := projectSource(snap, srcRunbookRuns, 10).([]map[string]any)
	if rows[0]["trigger"] != "schedule" {
		t.Fatalf("trigger = %v", rows[0]["trigger"])
	}
}

func TestSBOMInventoryCarriesPackagesAndDetail(t *testing.T) {
	withFacetHost(t, nil)
	snap := dockerSnapshot()
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcImageSBOM, OK: true})
	snap.Integrations.ImageSBOMs = []imageSBOMRow{
		{Image: "reg/web:1", Present: true, Format: "cyclonedx", Scanner: "trivy", Packages: 214},
		{Image: "reg/db:1"},
	}
	collectFacets(context.Background(), snap, []string{plugin.ReportFacetInventory}, plugin.ReportFacetRequest{}, false)
	p := snap.facet(plugin.ReportFacetInventory).platform(facetPlatformSBOM)
	if p == nil || !p.OK || len(p.Result.Inventory) != 1 {
		t.Fatalf("sbom = %+v", p)
	}
	if r := p.Result.Inventory[0]; r.Packages != 214 || r.Detail != "cyclonedx trivy" || r.Platform != facetPlatformSBOM {
		t.Fatalf("row = %+v", r)
	}
}
