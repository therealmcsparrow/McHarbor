// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

// hostStub serves canned envelopes by exact path; a path in deny answers 403 the
// way a route's RequirePermission gate does.
func hostStub(t *testing.T, routes map[string]string, deny ...string) *hostAPI {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, d := range deny {
			if r.URL.Path == d {
				http.Error(w, `{"success":false}`, http.StatusForbidden)
				return
			}
		}
		body, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeSourceBody(t, w, body)
	}))
	t.Cleanup(srv.Close)
	api := newHostAPI("", "en", "")
	api.baseURLs = []string{srv.URL}
	return api
}

func runSource(t *testing.T, api *hostAPI, key string, period Period) *Snapshot {
	t.Helper()
	snap := &Snapshot{}
	integrationJobs(context.Background(), api, snap, period)[key]()
	return snap
}

func TestBuildRunsAreReadPerDefinitionAndTrimmedToThePeriod(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/builds": `{"success":true,"data":[{"id":"d1","name":"web"}]}`,
		"/api/builds/d1/runs": `{"success":true,"data":{"items":[
			{"status":"succeeded","trigger":"webhook","ref":"main","commitSha":"0123456789abcdef0123","imageRefs":["reg/web:1"],"imageDigest":"sha256:aa","startedBy":"ann","startedAt":"2026-09-10T10:00:00Z","createdAt":"2026-09-10T10:00:00Z",
			 "sbomId":"","sbomError":"SENTINEL-SBOM-ERROR","redeploys":[{"environmentId":"e1","stack":"web","status":"redeployed"},{"environmentId":"e1","stack":"api","status":"skipped","reason":"creator_unavailable"},{"environmentId":"e1","stack":"db","status":"failed","reason":"SENTINEL-REDEPLOY-ERROR"}]},
			{"status":"failed","error":"SENTINEL-ERROR","createdAt":"2026-07-01T10:00:00Z"}],"total":2}}`,
	})
	p := Period{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}
	snap := runSource(t, api, srcBuildRuns, p)
	if st := sourceStatus(t, api, srcBuildRuns); !st.OK {
		t.Fatalf("not ok: %q", st.Note)
	}
	runs := snap.Integrations.BuildRuns
	if len(runs) != 1 || runs[0].Definition != "web" || runs[0].Commit != "0123456789ab" || runs[0].StartedBy != "ann" {
		t.Fatalf("runs = %+v", runs)
	}
	assertProjectsCatalogColumns(t, snap, srcBuildRuns)
	row := projectSource(snap, srcBuildRuns, 10).([]map[string]any)[0]
	if row["sbom_status"] != buildSBOMFailed || row["sbom_id"] != "" {
		t.Fatalf("sbom columns = %v / %v", row["sbom_id"], row["sbom_status"])
	}
	if got := strings.Join(row["redeploys"].([]string), "; "); got != "web: redeployed; api: skipped (creator_unavailable); db: failed" {
		t.Fatalf("redeploys = %q", got)
	}
	if raw, err := json.Marshal(row); err != nil || strings.Contains(string(raw), "SENTINEL") {
		t.Fatalf("an error text reached the report row: %s %v", raw, err)
	}
}

func TestBuildRunsReportSPDXStatusPerRun(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/builds": `{"success":true,"data":[{"id":"d1","name":"web"}]}`,
		"/api/builds/d1/runs": `{"success":true,"data":{"items":[
			{"status":"succeeded","startedAt":"2026-09-10T12:00:00Z","createdAt":"2026-09-10T12:00:00Z","sbomId":"s1","spdxSbomId":"spdx1","spdxSbomError":""},
			{"status":"succeeded","startedAt":"2026-09-10T11:00:00Z","createdAt":"2026-09-10T11:00:00Z","sbomId":"s2","spdxSbomId":"","spdxSbomError":"SENTINEL-SPDX-ERROR"},
			{"status":"succeeded","startedAt":"2026-09-10T10:00:00Z","createdAt":"2026-09-10T10:00:00Z"}],"total":3}}`,
	})
	snap := runSource(t, api, srcBuildRuns, Period{})
	assertProjectsCatalogColumns(t, snap, srcBuildRuns)
	rows := projectSource(snap, srcBuildRuns, 10).([]map[string]any)
	if len(rows) != 3 {
		t.Fatalf("rows = %v", rows)
	}
	want := [][2]string{{"spdx1", buildSBOMGenerated}, {"", buildSBOMFailed}, {"", buildSBOMNone}}
	for i, w := range want {
		if rows[i]["spdx_id"] != w[0] || rows[i]["spdx_status"] != w[1] {
			t.Fatalf("row %d spdx = %v / %v, want %v", i, rows[i]["spdx_id"], rows[i]["spdx_status"], w)
		}
	}
	if raw, err := json.Marshal(rows); err != nil || strings.Contains(string(raw), "SENTINEL") {
		t.Fatalf("an SPDX error text reached the report: %s %v", raw, err)
	}
}

func TestBuildRunsAreUnavailableWhenTheCallerLacksBuildsView(t *testing.T) {
	api := hostStub(t, map[string]string{}, "/api/builds")
	snap := runSource(t, api, srcBuildRuns, Period{})
	st := sourceStatus(t, api, srcBuildRuns)
	if st.OK || st.Note != noteDenied || len(snap.Integrations.BuildRuns) != 0 {
		t.Fatalf("status %+v rows %v", st, snap.Integrations.BuildRuns)
	}
}

func TestEveryRunReadDeniedMakesTheSourceUnavailable(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/builds": `{"success":true,"data":[{"id":"d1","name":"web"}]}`,
	}, "/api/builds/d1/runs")
	runSource(t, api, srcBuildRuns, Period{})
	if st := sourceStatus(t, api, srcBuildRuns); st.OK {
		t.Fatalf("a source whose every per-item read was refused must not report OK: %+v", st)
	}
}

func TestImageSBOMsReportPackageCountsAndMissingSBOMs(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/images": `{"success":true,"data":[{"Id":"i1","RepoTags":["reg/web:1"]},{"Id":"i2","RepoTags":["reg/db:1"]}]}`,
		"/api/scans/sbom/image": `{"success":true,"data":{"sboms":[
			{"format":"spdx","scanner":"trivy","packageCount":10,"createdAt":"2026-09-01T00:00:00Z"},
			{"format":"cyclonedx","scanner":"trivy","packageCount":214,"createdAt":"2026-09-02T00:00:00Z"}]}}`,
	})
	snap := runSource(t, api, srcImageSBOM, Period{})
	rows := snap.Integrations.ImageSBOMs
	if len(rows) != 2 || !rows[0].Present || rows[0].Packages != 214 || rows[0].Format != "cyclonedx" {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcImageSBOM)
}

func TestImageWithoutAnSBOMIsARowNotAFailure(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/images": `{"success":true,"data":[{"Id":"i1","RepoTags":["reg/web:1"]}]}`,
	})
	snap := runSource(t, api, srcImageSBOM, Period{})
	if st := sourceStatus(t, api, srcImageSBOM); !st.OK {
		t.Fatalf("not ok: %+v", st)
	}
	if r := snap.Integrations.ImageSBOMs; len(r) != 1 || r[0].Present {
		t.Fatalf("rows = %+v", r)
	}
}

func TestStackWritebackKeepsOnlyLinkedStacks(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/stacks":                   `{"success":true,"data":[{"name":"web"},{"name":"plain"}]}`,
		"/api/gitops/stacks/web/source": `{"success":true,"data":{"branch":"main","writeback":"pr","lastWritebackAt":"2026-09-10T10:00:00Z","lastWritebackCommit":"abcdef0123456789","lastWritebackBranch":"mcharbor/web","lastPullRequestUrl":"https://forge/pr/1","updatedBy":"ann"}}`,
	})
	snap := runSource(t, api, srcStackWriteback, Period{})
	rows := snap.Integrations.Writebacks
	if len(rows) != 1 || rows[0].Stack != "web" || rows[0].Mode != "pr" || rows[0].Commit != "abcdef012345" {
		t.Fatalf("rows = %+v", rows)
	}
	if st := sourceStatus(t, api, srcStackWriteback); !st.OK {
		t.Fatalf("an unlinked stack (404) must not fail the source: %+v", st)
	}
	assertProjectsCatalogColumns(t, snap, srcStackWriteback)
}

func TestConfigSyncRunsReadTheRunHistoryRouteNotTheAuditTrail(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/config-sync/runs": `{"success":true,"data":{"items":[{"id":"r1","user":"ann","status":"failed","created":2,"changed":1,"deleted":0,"skipped":1,"failed":2,"prune":true,"startedAt":"2026-09-10T10:00:00Z"}],"total":1}}`,
	})
	snap := runSource(t, api, srcConfigSyncRuns, Period{})
	r := snap.Integrations.ConfigSyncs
	if len(r) != 1 || r[0].Actor != "ann" || r[0].Result != "failed" || r[0].Created != 2 || r[0].Applied != 3 || r[0].Failed != 2 || !r[0].Prune || r[0].At != "2026-09-10T10:00:00Z" {
		t.Fatalf("rows = %+v", r)
	}
	assertProjectsCatalogColumns(t, snap, srcConfigSyncRuns)
}

func TestConfigSyncRunsAreUnavailableWithoutConfigSyncView(t *testing.T) {
	api := hostStub(t, map[string]string{"/api/config-sync/runs": `{"success":true,"data":{"items":[]}}`}, "/api/config-sync/runs")
	snap := runSource(t, api, srcConfigSyncRuns, Period{})
	if st := sourceStatus(t, api, srcConfigSyncRuns); st.OK {
		t.Fatalf("a refused read must mark the source unavailable: %+v", st)
	}
	if len(snap.Integrations.ConfigSyncs) != 0 {
		t.Fatalf("no rows may appear: %+v", snap.Integrations.ConfigSyncs)
	}
}

func TestMaintenanceHistoryMapsTheHostShapeAndKeepsOverlappingWindows(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/maintenance/history": `{"success":true,"data":{"items":[
			{"id":"m1","environmentId":"e1","environmentName":"prod","startedAt":"2026-08-31T22:00:00Z","endedAt":"2026-09-01T02:00:00Z","reason":"kernel","startedBy":"ann","endedBy":"ann","source":"manual","drained":3,"moved":2,"failed":1},
			{"id":"m2","environmentName":"prod","startedAt":"2026-06-01T22:00:00Z","endedAt":"2026-06-01T23:00:00Z"}],"total":2}}`,
	})
	p := Period{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}
	snap := runSource(t, api, srcMaintenance, p)
	rows := snap.Integrations.Maintenance
	if len(rows) != 1 || rows[0].Environment != "prod" || rows[0].Moved != 2 || rows[0].Failed != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	projected := projectSource(snap, srcMaintenance, 10).([]map[string]any)
	if projected[0]["duration_minutes"] != 240 {
		t.Fatalf("duration = %v", projected[0]["duration_minutes"])
	}
	assertProjectsCatalogColumns(t, snap, srcMaintenance)
}

func TestStatusPageUptimeReadsEachPagePreview(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/status-pages":            `{"success":true,"data":[{"id":"p1","title":"Public","published":true}]}`,
		"/api/status-pages/p1/preview": `{"success":true,"data":{"components":[{"name":"API","state":"operational","uptimePercent":99.95},{"name":"New","state":"unknown","uptimePercent":null}]}}`,
	})
	snap := runSource(t, api, srcStatusPages, Period{})
	rows := snap.Integrations.StatusPages
	if len(rows) != 2 || rows[0].Uptime == nil || *rows[0].Uptime != 99.95 || rows[1].Uptime != nil {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcStatusPages)
}

func TestStackBackupsCountRunsAndFailuresInThePeriod(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/gitops/stack-backups":          `{"success":true,"data":[{"id":"pl1","name":"nightly","branch":"main","cron":"0 2 * * *","enabled":true,"lastRunAt":"2026-09-10T02:00:00Z","lastStatus":"failed","lastCommit":"abcdef0123456789","lastError":"SENTINEL-ERROR"}]}`,
		"/api/gitops/stack-backups/pl1/runs": `{"success":true,"data":[{"status":"succeeded","startedAt":"2026-09-09T02:00:00Z"},{"status":"failed","startedAt":"2026-09-10T02:00:00Z"},{"status":"failed","startedAt":"2026-01-10T02:00:00Z"}]}`,
	})
	p := Period{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}
	snap := runSource(t, api, srcStackGitBackups, p)
	r := snap.Integrations.StackBackups
	if len(r) != 1 || r[0].Runs != 2 || r[0].Failed != 1 || r[0].LastCommit != "abcdef012345" {
		t.Fatalf("rows = %+v", r)
	}
	if v := projectSource(snap, srcStackGitBackups, 10); strings.Contains(strings.ToLower(mustJSON(t, v)), "sentinel") {
		t.Fatal("the backup error text reached the projection")
	}
	assertProjectsCatalogColumns(t, snap, srcStackGitBackups)
}

func TestStackBackupsNeedTheGlobalBackupsViewKey(t *testing.T) {
	api := hostStub(t, map[string]string{}, "/api/gitops/stack-backups")
	runSource(t, api, srcStackGitBackups, Period{})
	if st := sourceStatus(t, api, srcStackGitBackups); st.OK || st.Note != noteDenied {
		t.Fatalf("status = %+v", st)
	}
}

func TestIntegrationSourcesAreWiredIntoTheirReports(t *testing.T) {
	for key, srcs := range integrationReportSources {
		rt, ok := reportTypeByKey(key)
		if !ok {
			t.Fatalf("%s is not a report type", key)
		}
		for _, s := range srcs {
			if !contains(rt.Sources, s) {
				t.Errorf("%s does not collect %s", key, s)
			}
		}
		if _, ok := builders()[key]; !ok {
			t.Errorf("%s has no builder", key)
		}
	}
	jobs := collectJobs(context.Background(), nil, &Snapshot{}, Period{})
	for _, d := range integrationSourceCatalog() {
		if _, ok := jobs[d.Key]; !ok {
			t.Errorf("no collector job fills %s", d.Key)
		}
	}
}

func TestChangeReportPrintsBuildRunsOnlyWhenTheSourceAnswered(t *testing.T) {
	snap := resTestSnap(t, false)
	snap.Integrations.BuildRuns = []buildRunRow{{Definition: "web", Status: "failed", Commit: "abc"}}
	b := resTestCtx(t, TypeChangeDelivery, snap)
	if got := buildChangeIntegrations(b); len(got) != 0 {
		t.Fatalf("an unanswered source printed %d sections", len(got))
	}
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcBuildRuns, OK: true})
	secs := buildChangeIntegrations(b)
	if len(secs) != 1 || !strings.Contains(rbSectionText(secs), "web") {
		t.Fatalf("sections = %+v", secs)
	}
}

func assertProjectsCatalogColumns(t *testing.T, snap *Snapshot, key string) {
	t.Helper()
	var promised []string
	for _, d := range sourceCatalog() {
		if d.Key == key {
			promised = append([]string(nil), d.Columns...)
		}
	}
	rows, ok := projectSource(snap, key, 10).([]map[string]any)
	if !ok || len(rows) == 0 || len(promised) == 0 {
		t.Fatalf("%s: projected %v, catalog %v", key, rows, promised)
	}
	got := make([]string, 0, len(rows[0]))
	for k := range rows[0] {
		got = append(got, k)
	}
	sort.Strings(got)
	sort.Strings(promised)
	if strings.Join(got, ",") != strings.Join(promised, ",") {
		t.Fatalf("%s: row columns %v, catalog promises %v", key, got, promised)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
