// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const slaBody = `{"success":true,"data":{"items":[
	{"subjectType":"vm","subjectId":"v1","subjectName":"mail","status":"up","source":"type","uptime":{"target":99.9,"percent":100,"allowedSeconds":2592,"usedSeconds":0,"met":true},"availability":{"target":null,"percent":99,"allowedSeconds":0,"usedSeconds":900,"met":null}},
	{"subjectType":"container","subjectId":"web","subjectName":"web","status":"up","source":"subject","uptime":{"target":99.9,"percent":98.04,"allowedSeconds":2592,"usedSeconds":50700,"met":false},"availability":{"target":99.5,"percent":98,"allowedSeconds":12960,"usedSeconds":51000,"met":false}},
	{"subjectType":"k8s_pod","subjectId":"c1/u1","subjectName":"api-0","status":"unknown","source":"type","uptime":{"target":99,"percent":null,"allowedSeconds":25920,"usedSeconds":0,"met":null},"availability":{"target":null,"percent":null,"allowedSeconds":0,"usedSeconds":0,"met":null}},
	{"subjectType":"container","subjectId":"tmp","subjectName":"tmp","status":"up","source":"","uptime":{"target":null,"percent":100,"allowedSeconds":0,"usedSeconds":0,"met":null},"availability":{"target":null,"percent":100,"allowedSeconds":0,"usedSeconds":0,"met":null}}
],"total":4}}`

// TestSLASourceMeasuresTheReportPeriod: the figures cover the period on the cover, not the
// interface's 30 days, and every row projects onto the catalog's columns.
func TestSLASourceMeasuresTheReportPeriod(t *testing.T) {
	var query []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/availability/sla" {
			http.NotFound(w, r)
			return
		}
		query = append(query, r.URL.RawQuery)
		writeSourceBody(t, w, slaBody)
	}))
	t.Cleanup(srv.Close)
	api := newHostAPI("", "en", "e1")
	api.baseURLs = []string{srv.URL}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	snap := runSource(t, api, srcSLA, Period{Start: start, End: start.AddDate(0, 1, 0)})
	if st := sourceStatus(t, api, srcSLA); !st.OK || len(snap.Integrations.SLA) != 4 {
		t.Fatalf("status %+v, %d rows", st, len(snap.Integrations.SLA))
	}
	if len(query) != 1 || !strings.Contains(query[0], "from=2026-11-01T00%3A00%3A00Z") || !strings.Contains(query[0], "to=2026-12-01T00%3A00%3A00Z") {
		t.Fatalf("queries = %v", query)
	}
	assertProjectsCatalogColumns(t, snap, srcSLA)
}

// TestSLASectionCountsBrokenAndUnseenApart: something never observed is neither kept nor
// broken, a workload without a target is not listed, and broken promises come first.
func TestSLASectionCountsBrokenAndUnseenApart(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/environments":     `{"success":true,"data":[{"id":"e1","name":"prod"}]}`,
		"/api/availability/sla": slaBody,
	})
	snap := runSource(t, api, srcSLA, Period{})
	if got := buildSLASection(&buildCtx{snap: snap}); got != nil {
		t.Fatal("a section was printed for a source that did not answer")
	}
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcSLA, OK: true})
	for _, kind := range []string{TypeAvailability, TypeUptimeAvailability} {
		found := false
		for _, s := range withIntegrationSources(kind, nil) {
			found = found || s == srcSLA
		}
		if !found || integrationExtras[kind] == nil {
			t.Errorf("%s does not carry the SLA targets", kind)
		}
	}
	secs := buildSLASection(&buildCtx{snap: snap})
	if len(secs) != 1 {
		t.Fatalf("sections = %d", len(secs))
	}
	values := map[string]string{}
	var rows [][]Cell
	for _, b := range secs[0].Blocks {
		for _, k := range b.KPIs {
			values[k.Label] = k.Value
		}
		if len(b.Rows) > 0 {
			rows = b.Rows
		}
	}
	if values["With a target"] != "3" || values["Kept"] != "1" || values["Broken"] != "1" || values["Not observed"] != "1" {
		t.Fatalf("summary = %v", values)
	}
	if len(rows) != 3 || rows[0][0].Text != "web" || !strings.HasSuffix(rows[0][5].Text, "over") {
		t.Fatalf("rows = %+v", rows)
	}
}

// TestSLADeniedIsNotEmpty: without availability.view the source is unavailable, not empty.
func TestSLADeniedIsNotEmpty(t *testing.T) {
	api := hostStub(t, map[string]string{"/api/environments": `{"success":true,"data":[{"id":"e1","name":"prod"}]}`}, "/api/availability/sla")
	runSource(t, api, srcSLA, Period{})
	if st := sourceStatus(t, api, srcSLA); st.OK {
		t.Fatal("a denied read was reported as OK, which prints as no targets")
	}
}
