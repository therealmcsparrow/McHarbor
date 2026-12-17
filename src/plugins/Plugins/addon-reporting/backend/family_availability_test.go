// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const availabilitySubjectsBody = `{"success":true,"data":{"items":[
	{"subjectType":"container","subjectId":"web","subjectName":"web","groupKey":"shop","status":"up","since":"2026-12-01T00:00:00Z","uptime24h":100,"uptime7d":99.9,"uptime30d":97.5,"environmentId":"e1"},
	{"subjectType":"k8s_pod","subjectId":"uid-1","subjectName":"api-0","groupKey":"prod","status":"degraded","since":"2026-12-02T00:00:00Z","uptime24h":null,"uptime7d":null,"uptime30d":null,"environmentId":"e1"}
],"total":2,"page":1,"perPage":100,"totalPages":1}}`

// TestAvailabilitySourceReadsEveryEnvironment: an all-environment report reads the
// subjects of each environment, since the host route answers per environment, and the
// rows project onto exactly the catalog's columns.
func TestAvailabilitySourceReadsEveryEnvironment(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/environments":          `{"success":true,"data":[{"id":"e1","name":"prod"},{"id":"e2","name":"lab"}]}`,
		"/api/availability/subjects": availabilitySubjectsBody,
	})
	snap := runSource(t, api, srcAvailability, Period{})
	if st := sourceStatus(t, api, srcAvailability); !st.OK {
		t.Fatalf("not ok: %q", st.Note)
	}
	rows := snap.Integrations.Availability
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want two subjects in each of two environments", len(rows))
	}
	assertProjectsCatalogColumns(t, snap, srcAvailability)
	if rows[0].Uptime30d == nil || *rows[0].Uptime30d != 97.5 || rows[1].Uptime30d != nil {
		t.Fatalf("uptime columns = %+v / %+v", rows[0], rows[1])
	}
}

// pagedSubjects serves total subjects for one environment, a page at a time as the host does.
func pagedSubjects(t *testing.T, total int) *hostAPI { return pagedSubjectsFailing(t, total, 0) }

// pagedSubjectsFailing is pagedSubjects whose page failPage answers 500 (0: none does).
func pagedSubjectsFailing(t *testing.T, total, failPage int) *hostAPI {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		if page < 1 || size < 1 || size > 100 || page == failPage {
			http.Error(w, `{"success":false}`, http.StatusBadRequest)
			return
		}
		items := []map[string]any{}
		for i := (page - 1) * size; i < min(page*size, total); i++ {
			items = append(items, map[string]any{"subjectType": "container", "subjectId": "c" + strconv.Itoa(i), "subjectName": "c" + strconv.Itoa(i), "status": "up"})
		}
		writeSourceBody(t, w, mustJSON(t, map[string]any{"success": true, "data": map[string]any{"items": items, "total": total}}))
	}))
	t.Cleanup(srv.Close)
	api := newHostAPI("", "en", "e1")
	api.baseURLs = []string{srv.URL}
	return api
}

// TestAvailabilitySourceReadsEveryPage: an environment with more subjects than one page
// is read to the end, not cut at the first 100.
func TestAvailabilitySourceReadsEveryPage(t *testing.T) {
	api := pagedSubjects(t, 250)
	snap := runSource(t, api, srcAvailability, Period{})
	if got := len(snap.Integrations.Availability); got != 250 {
		t.Fatalf("read %d subjects, want all 250", got)
	}
	if snap.Integrations.AvailabilityOmitted != 0 || sourceStatus(t, api, srcAvailability).Note != "" {
		t.Fatalf("an uncapped read reported omissions: %d %q", snap.Integrations.AvailabilityOmitted, sourceStatus(t, api, srcAvailability).Note)
	}
}

// TestAvailabilitySourceSaysWhenItStopsAtTheCap: past the per-environment cap the source
// says how many it left out, in its note and in the printed section.
func TestAvailabilitySourceSaysWhenItStopsAtTheCap(t *testing.T) {
	api := pagedSubjects(t, availabilitySubjectCap+150)
	snap := runSource(t, api, srcAvailability, Period{})
	if got := len(snap.Integrations.Availability); got != availabilitySubjectCap {
		t.Fatalf("read %d, want the %d cap", got, availabilitySubjectCap)
	}
	if snap.Integrations.AvailabilityOmitted != 150 {
		t.Fatalf("omitted = %d, want 150", snap.Integrations.AvailabilityOmitted)
	}
	if note := sourceStatus(t, api, srcAvailability).Note; !strings.Contains(note, "150 subjects beyond the first") {
		t.Fatalf("note = %q", note)
	}
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcAvailability, OK: true})
	secs := buildAvailabilityHistory(&buildCtx{snap: snap})
	if len(secs) != 1 || !strings.Contains(mustJSON(t, secs[0]), "Not every subject was read") {
		t.Fatal("the printed section does not say subjects were left out")
	}
}

// TestAvailabilitySourceSaysWhenAPageFailed: a page that fails after the first keeps the rows
// read so far and says a page failed, not that the cap was reached.
func TestAvailabilitySourceSaysWhenAPageFailed(t *testing.T) {
	api := pagedSubjectsFailing(t, 250, 2)
	snap := runSource(t, api, srcAvailability, Period{})
	if got := len(snap.Integrations.Availability); got != 100 {
		t.Fatalf("read %d, want the first page's 100", got)
	}
	note := sourceStatus(t, api, srcAvailability).Note
	if !strings.Contains(note, "a page failed") || strings.Contains(note, "beyond the first") {
		t.Fatalf("note = %q, want a page failure and no cap", note)
	}
}

// TestAvailabilitySourceStatesTheEnvironmentCap: environments past the cap are named as
// left out rather than silently dropped.
func TestAvailabilitySourceStatesTheEnvironmentCap(t *testing.T) {
	envs := []map[string]any{}
	for i := range availabilityEnvCap + 2 {
		envs = append(envs, map[string]any{"id": "e" + strconv.Itoa(i), "name": "env" + strconv.Itoa(i)})
	}
	api := hostStub(t, map[string]string{
		"/api/environments":          mustJSON(t, map[string]any{"success": true, "data": envs}),
		"/api/availability/subjects": `{"success":true,"data":{"items":[],"total":0}}`,
	})
	snap := runSource(t, api, srcAvailability, Period{})
	if snap.Integrations.AvailabilityEnvsOmitted != 2 {
		t.Fatalf("environments omitted = %d, want 2", snap.Integrations.AvailabilityEnvsOmitted)
	}
	if note := sourceStatus(t, api, srcAvailability).Note; !strings.Contains(note, "2 environments beyond the first 50") {
		t.Fatalf("note = %q", note)
	}
}

// TestAvailabilitySourceDenied: a caller without availability.view gets the source marked
// unavailable, not an empty table that reads as "everything was up".
func TestAvailabilitySourceDenied(t *testing.T) {
	api := hostStub(t, map[string]string{
		"/api/environments": `{"success":true,"data":[{"id":"e1","name":"prod"}]}`,
	}, "/api/availability/subjects")
	runSource(t, api, srcAvailability, Period{})
	if st := sourceStatus(t, api, srcAvailability); st.OK {
		t.Fatal("a denied availability source was reported OK")
	}
}

// TestAvailabilityIsPartOfTheAvailabilityReport: the built-in availability report collects
// the source and prints the least available subjects first.
func TestAvailabilityIsPartOfTheAvailabilityReport(t *testing.T) {
	found := false
	for _, s := range integrationReportSources[TypeAvailability] {
		found = found || s == srcAvailability
	}
	if !found {
		t.Fatal("the availability report does not collect the availability history")
	}
	api := hostStub(t, map[string]string{
		"/api/environments":          `{"success":true,"data":[{"id":"e1","name":"prod"}]}`,
		"/api/availability/subjects": availabilitySubjectsBody,
	})
	snap := &Snapshot{}
	integrationJobs(context.Background(), api, snap, Period{})[srcAvailability]()
	snap.Sources = append(snap.Sources, SourceStatus{Key: srcAvailability, OK: true})
	sorted := append([]availabilityRow(nil), snap.Integrations.Availability...)
	sortByWorst30d(sorted)
	if sorted[0].Subject != "web" {
		t.Fatalf("first row = %s, want the 97.5%% container ahead of the pod with no data", sorted[0].Subject)
	}
	if secs := buildAvailabilityHistory(&buildCtx{snap: snap}); len(secs) != 1 {
		t.Fatalf("sections = %d, want 1", len(secs))
	}
}
