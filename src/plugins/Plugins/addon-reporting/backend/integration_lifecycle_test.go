// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func TestEnvMigrationsKeepFinishedOnesInThePeriodAndCountTheirItems(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/envmigrate": `{"success":true,"data":[
			{"sourceEnv":"e1","targetEnv":"e2","mode":"per_stack","status":"done","startedByName":"ann","startedAt":"2026-09-10T10:00:00Z","finishedAt":"2026-09-10T11:00:00Z","committedContainers":"done","committedVolumes":"",
			 "plan":{"sourceName":"old","targetName":"new"},
			 "items":[{"kind":"stack","status":"done","bytesDone":100},{"kind":"stack","status":"rolled_back","bytesDone":50},{"kind":"container","status":"done","bytesDone":5},{"kind":"secret","status":"done"}]},
			{"sourceEnv":"e1","targetEnv":"e2","status":"done","finishedAt":"2026-06-01T11:00:00Z","items":[]},
			{"sourceEnv":"e1","targetEnv":"e2","status":"running","startedAt":"2026-09-12T10:00:00Z","items":[]}]}`,
	})
	p := Period{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}
	snap := runSource(t, api, srcEnvMigrations, p)
	if st := sourceStatus(t, api, srcEnvMigrations); !st.OK {
		t.Fatalf("not ok: %+v", st)
	}
	rows := snap.Integrations.EnvMigrations
	if len(rows) != 1 {
		t.Fatalf("rows = %+v; want only the one that finished in September", rows)
	}
	r := rows[0]
	if r.Source != "old" || r.Target != "new" || r.StartedBy != "ann" || r.StacksMoved != 1 || r.StacksRolledBack != 1 || r.ContainersMoved != 1 || r.BytesCopied != 155 || r.CommittedContainers != "done" {
		t.Fatalf("row = %+v", r)
	}
	assertProjectsCatalogColumns(t, snap, srcEnvMigrations)
}

func TestEnvMigrationsAreUnavailableWithoutThePermission(t *testing.T) {
	api := hostStub(t, nil, "/api/envmigrate")
	runSource(t, api, srcEnvMigrations, Period{})
	if st := sourceStatus(t, api, srcEnvMigrations); st.OK || st.Note != noteDenied {
		t.Fatalf("status = %+v", st)
	}
}

func TestSignInsAskTheHostForThePeriodAndProjectTheDescriptorColumns(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users/sign-ins" {
			http.NotFound(w, r)
			return
		}
		query = r.URL.RawQuery
		writeSourceBody(t, w, `{"success":true,"data":{"items":[
			{"username":"ann","createdAt":"2026-09-10T10:00:00Z","ipAddress":"203.0.113.7","browser":"Firefox","succeeded":true},
			{"username":"bob","createdAt":"2026-09-10T11:00:00Z","ipAddress":"198.51.100.2","browser":"curl","succeeded":false,"reason":"invalid_credentials"}],"total":2}}`)
	}))
	t.Cleanup(srv.Close)
	api := newHostAPI("", "en", "")
	api.baseURLs = []string{srv.URL}
	p := Period{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}
	snap := runSource(t, api, srcSignIns, p)
	if !strings.Contains(query, "since=2026-09-01T00%3A00%3A00Z") || !strings.Contains(query, "until=2026-09-30T00%3A00%3A00Z") {
		t.Fatalf("the period never reached the host: %q", query)
	}
	rows := snap.Integrations.SignIns
	if len(rows) != 2 || rows[0].Result != "succeeded" || rows[1].Result != "failed" || rows[1].Reason != "invalid_credentials" {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcSignIns)
}

func TestSignInsAreUnavailableWithoutSessionsView(t *testing.T) {
	api := hostStub(t, nil, "/api/users/sign-ins")
	runSource(t, api, srcSignIns, Period{})
	if st := sourceStatus(t, api, srcSignIns); st.OK || st.Note != noteDenied {
		t.Fatalf("status = %+v", st)
	}
}

func secretSourceStub(t *testing.T) *hostAPI {
	return hostStub(t, map[string]string{
		"/api/secrets/sources/inventory": `{"success":true,"data":[
			{"id":"s1","name":"bao","providerType":"openbao","mode":"copy","cacheTtlSeconds":300,"lastTestAt":"2026-12-01T00:00:00Z","lastTestOk":true,"available":true,"usage":{"copies":3,"lastSyncedAt":"2026-12-02T00:00:00Z","approvals":2}},
			{"id":"s2","name":"old","providerType":"gone","mode":"live","cacheTtlSeconds":10,"lastTestOk":false,"lastTestCode":"err.secret_source.unavailable","available":false,"usage":{"copies":0,"approvals":0}}]}`,
	})
}

func TestSecretSourcesCarryUsageAndTestOutcome(t *testing.T) {
	snap := runSource(t, secretSourceStub(t), srcSecretSources, Period{})
	rows := snap.Integrations.SecretSources
	if len(rows) != 2 || rows[0].Copies != 3 || rows[0].Approvals != 2 || rows[0].LastTest != "ok" || rows[1].Available || !strings.Contains(rows[1].LastTest, "unavailable") {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcSecretSources)
}

func TestSecretsReportFlagsASourceNobodyServes(t *testing.T) {
	snap := resTestSnap(t, false)
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcSecretSources, OK: true})
	snap.Integrations.SecretSources = []secretSourceRow{{Source: "old", Provider: "gone", LastTest: "never tested", Available: false}}
	secs := buildSecretSourceSection(resTestCtx(t, TypeSecretsHygiene, snap))
	if len(secs) != 1 || !strings.Contains(rbSectionText(secs), "plugin missing") {
		t.Fatalf("sections = %+v", secs)
	}
	snap.Sources = nil
	if got := buildSecretSourceSection(resTestCtx(t, TypeSecretsHygiene, snap)); len(got) != 0 {
		t.Fatalf("an unanswered source printed %d sections", len(got))
	}
}

func TestSecretSourcesJoinTheSecretsReportSources(t *testing.T) {
	rt, ok := reportTypeByKey(TypeSecretsHygiene)
	if !ok || !contains(rt.Sources, srcSecretSources) || !contains(rt.Sources, srcSecretRefs) {
		t.Fatalf("secrets report sources = %v", rt.Sources)
	}
	rt, _ = reportTypeByKey(TypeChangeDelivery)
	if !contains(rt.Sources, srcEnvMigrations) {
		t.Fatalf("change report sources = %v", rt.Sources)
	}
}

func danglingRefStub(t *testing.T) *hostAPI {
	return hostStub(t, map[string]string{
		"/api/secrets/sources/dangling": `{"success":true,"data":[
			{"source":"bao","ref":"ext://bao/kv/db","reason":"removed","resourceType":"stack","resourceId":"s1","resourceName":"shop","environmentId":"e1","removedAt":"2026-12-10T00:00:00Z"},
			{"source":"old","ref":"ext://old/kv/api","reason":"renamed","resourceType":"container","resourceId":"abc123"}]}`,
	})
}

func TestDanglingRefsNameTheResourceAndWhy(t *testing.T) {
	snap := runSource(t, danglingRefStub(t), srcSecretRefs, Period{})
	rows := snap.Integrations.DanglingRefs
	if len(rows) != 2 || rows[0].Resource != "shop" || rows[0].Reason != "removed" || rows[1].Resource != "abc123" || rows[1].Reason != "renamed" {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcSecretRefs)
}

func TestSecretsReportFlagsAReferenceToARemovedSource(t *testing.T) {
	snap := resTestSnap(t, false)
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcSecretRefs, OK: true})
	snap.Integrations.DanglingRefs = []danglingRefRow{{Source: "bao", Ref: "ext://bao/kv/db", Reason: "removed", ResourceType: "stack", Resource: "shop"}}
	secs := buildSecretSourceSection(resTestCtx(t, TypeSecretsHygiene, snap))
	text := rbSectionText(secs)
	if len(secs) != 1 || !strings.Contains(text, "ext://bao/kv/db") || !strings.Contains(text, "source removed") {
		t.Fatalf("sections = %+v", secs)
	}
	snap.Integrations.DanglingRefs = nil
	if text := rbSectionText(buildSecretSourceSection(resTestCtx(t, TypeSecretsHygiene, snap))); !strings.Contains(text, "No stack, container or workflow") {
		t.Fatalf("an empty list must say so: %q", text)
	}
	snap.Sources = nil
	if got := buildSecretSourceSection(resTestCtx(t, TypeSecretsHygiene, snap)); len(got) != 0 {
		t.Fatalf("an unanswered source printed %d sections", len(got))
	}
}

func TestDanglingRefsAreUnavailableWithoutSecretsView(t *testing.T) {
	api := hostStub(t, nil, "/api/secrets/sources/dangling")
	runSource(t, api, srcSecretRefs, Period{})
	if st := sourceStatus(t, api, srcSecretRefs); st.OK || st.Note != noteDenied {
		t.Fatalf("status = %+v", st)
	}
}

func dataRootStub(t *testing.T) *hostAPI {
	return hostStub(t, map[string]string{
		"/api/environments": `{"success":true,"data":[{"id":"e1","name":"prod"},{"id":"e2","name":"lab"}]}`,
		"/api/data-root/e1": `{"success":true,"data":{"dataRoot":"/srv/data","checkFsType":"ext4","checkFreeBytes":10737418240,"checkedAt":"2026-12-01T00:00:00Z","workloads":4}}`,
		"/api/data-root/e2": `{"success":true,"data":{"dataRoot":""}}`,
	})
}

func TestDataRootsListOnlyEnvironmentsWithARootAndFeedTheCapacityFacet(t *testing.T) {
	snap := runSource(t, dataRootStub(t), srcDataRoot, Period{})
	rows := snap.Integrations.DataRoots
	if len(rows) != 1 || rows[0].Environment != "prod" || rows[0].FsType != "ext4" || rows[0].FreeBytes != 10<<30 || rows[0].Workloads != 4 {
		t.Fatalf("rows = %+v", rows)
	}
	assertProjectsCatalogColumns(t, snap, srcDataRoot)

	snap.Sources = append(snap.Sources, SourceStatus{Key: srcDataRoot, OK: true})
	got := integrationFacets(snap, plugin.ReportFacetCapacity)
	if len(got) != 1 || got[0].Platform != facetPlatformDataRoot || !got[0].OK || len(got[0].Result.Capacity) != 1 {
		t.Fatalf("facet = %+v", got)
	}
	if c := got[0].Result.Capacity[0]; c.Capacity != 10 || c.Unit != "GiB" || c.HasUsed || c.Environment != "prod" {
		t.Fatalf("capacity row = %+v", c)
	}
}

func TestDataRootFacetSkipsAnEnvironmentThatWasNeverChecked(t *testing.T) {
	d := &integrationsData{DataRoots: []dataRootRow{{Environment: "prod", Root: "/srv/data"}}}
	if got := dataRootCapacity(d); len(got.Capacity) != 0 {
		t.Fatalf("a root with no reading produced %+v", got.Capacity)
	}
}

func TestDataRootsAreUnavailableWithoutEnvironmentsView(t *testing.T) {
	api := hostStub(t, nil, "/api/environments")
	runSource(t, api, srcDataRoot, Period{})
	if st := sourceStatus(t, api, srcDataRoot); st.OK || st.Note != noteDenied {
		t.Fatalf("status = %+v", st)
	}
}

func TestLifecycleSourcesAreOfferedAndCollected(t *testing.T) {
	jobs := collectJobs(context.Background(), nil, &Snapshot{}, Period{})
	for _, k := range []string{srcEnvMigrations, srcSignIns, srcSecretSources, srcSecretRefs, srcDataRoot} {
		if _, ok := jobs[k]; !ok {
			t.Errorf("no collector job fills %s", k)
		}
		found := false
		for _, d := range sourceCatalog() {
			found = found || d.Key == k
		}
		if !found {
			t.Errorf("%s is not in the planner catalog", k)
		}
	}
}
