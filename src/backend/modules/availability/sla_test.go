// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"net/http"
	"testing"
	"time"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
)

func p(v float64) *float64 { return &v }

// TestSLAFigures: uptime spends only down time, availability spends degraded time too, and
// the allowance is a share of the whole window however little of it was observed.
func TestSLAFigures(t *testing.T) {
	h := time.Hour
	spans := []Span{span(StatusUp, 0, 7*h), span(StatusDegraded, 7*h, 8*h), span(StatusDown, 8*h, 8*h+30*time.Minute), span(StatusUnknown, 8*h+30*time.Minute, 20*h)}
	st := buildSLA(spans, SLATarget{UptimeTarget: p(99.9), AvailabilityTarget: p(99.9)}, SLASourceSubject, t0, t0.AddDate(0, 0, 30), t0.Add(20*h))
	if st.Uptime.AllowedSeconds != 2592 || st.Uptime.UsedSeconds != 1800 || !*st.Uptime.Met {
		t.Fatalf("uptime = %+v, want 30 of 43.2 minutes used and kept", st.Uptime)
	}
	if st.Availability.UsedSeconds != 5400 || *st.Availability.Met {
		t.Fatalf("availability = %+v, want 90 minutes used and broken", st.Availability)
	}
	near(t, "uptime percent", st.Uptime.Percent, 8.0/8.5*100)
	near(t, "availability percent", st.Availability.Percent, 7.0/8.5*100)
}

// TestSLAWithoutObservedTimeHasNoVerdict: a target on something never seen is not "kept".
func TestSLAWithoutObservedTimeHasNoVerdict(t *testing.T) {
	st := buildSLA(nil, SLATarget{UptimeTarget: p(99)}, SLASourceType, t0, t0.AddDate(0, 0, 30), t0.Add(time.Hour))
	if st.Uptime.Met != nil || allowanceOf(st.Uptime) != nil {
		t.Fatalf("an unseen subject got a verdict: %+v", st.Uptime)
	}
}

func seedSLA(t *testing.T) (*Service, time.Time) {
	t.Helper()
	svc := NewService(newTestDB(t))
	now := t0.AddDate(0, 0, 10)
	svc.now = func() time.Time { return now }
	rec := func(name, status string, at time.Time) {
		if _, err := svc.store.Record(t.Context(), ctr(name), status, "", at); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"steady", "flaky"} {
		rec(name, StatusUp, t0)
	}
	rec("flaky", StatusDown, t0.Add(24*time.Hour))
	rec("flaky", StatusUp, t0.Add(26*time.Hour))
	return svc, now
}

// TestSubjectTargetsReplaceTheTypeDefault, and removing them falls back to it.
func TestSubjectTargetsReplaceTheTypeDefault(t *testing.T) {
	svc, now := seedSLA(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(svc.SetSLATarget(ctx, "e1", SubjectContainer, "", SLATargetInput{UptimeTarget: p(99.9), AvailabilityTarget: p(99)}, "op"))
	must(svc.SetSLATarget(ctx, "e1", SubjectContainer, "flaky", SLATargetInput{UptimeTarget: p(90)}, "op"))
	must(svc.SetSLATarget(ctx, "e1", SubjectContainer, "flaky", SLATargetInput{UptimeTarget: p(95)}, "op"))
	from, to := slaWindow(30, now)
	list, err := svc.SLA(ctx, "e1", []string{SubjectContainer}, "", from, to)
	must(err)
	if len(list) != 2 || list[0].SubjectID != "flaky" {
		t.Fatalf("list = %+v, want the one closest to its limit first", list)
	}
	f := list[0]
	if f.Source != SLASourceSubject || *f.Uptime.Target != 95 || f.Availability.Target != nil {
		t.Fatalf("flaky = %+v, want its own row alone, last write winning", f)
	}
	if s := list[1]; s.Source != SLASourceType || *s.Uptime.Target != 99.9 || *s.Availability.Target != 99 {
		t.Fatalf("steady = %+v, want the type default", s)
	}
	if found, err := svc.store.DeleteSLATarget(ctx, "e1", SubjectContainer, "flaky"); err != nil || !found {
		t.Fatalf("delete = %v %v", found, err)
	}
	got, err := NewReader(svc).SLA(ctx, []readc.Ref{{Index: 4, EnvironmentID: "e1", SubjectType: SubjectContainer, SubjectID: "flaky"}, {Index: 5, EnvironmentID: "e2", SubjectType: SubjectContainer, SubjectID: "flaky"}}, 30, now)
	must(err)
	if got[0].Index != 4 || got[0].Uptime == nil || got[0].Uptime.Target != 99.9 || got[0].Uptime.UsedSeconds != 7200 {
		t.Fatalf("reader = %+v, want the default and 2 hours used", got[0].Uptime)
	}
	if got[1].Uptime != nil {
		t.Fatal("a target leaked into another environment")
	}
}

// TestSLATargetRoutes covers the refusals and that a plugin's type needs the plugin's own key.
func TestSLATargetRoutes(t *testing.T) {
	f := newAPIFixture(t)
	const web = "/sla/targets?env=e1&subject_type=container&subject_id=web"
	for body, want := range map[string]int{
		`{"uptimeTarget":99.95}`:                             http.StatusOK,
		`{"uptimeTarget":0}`:                                 http.StatusBadRequest,
		`{"uptimeTarget":100.1}`:                             http.StatusBadRequest,
		`{"uptimeTarget":null,"availabilityTarget":null}`:    http.StatusBadRequest,
		`{"uptimeTarget":100,"availabilityTarget":0.000001}`: http.StatusOK,
	} {
		if code, _ := f.do(t, http.MethodPut, web, body); code != want {
			t.Errorf("PUT %s = %d, want %d", body, code, want)
		}
	}
	if code, _ := f.do(t, http.MethodPut, "/sla/targets?env=e1&subject_type=one_pod", `{"uptimeTarget":99}`); code != http.StatusForbidden {
		t.Errorf("a plugin type without its key = %d, want 403", code)
	}
	if code, _ := f.do(t, http.MethodDelete, web, ""); code != http.StatusOK {
		t.Errorf("DELETE = %d", code)
	}
	if code, _ := f.do(t, http.MethodDelete, web, ""); code != http.StatusNotFound {
		t.Errorf("second DELETE = %d, want 404", code)
	}
	if code, _ := f.do(t, http.MethodGet, "/sla?env=e1&days=0", ""); code != http.StatusBadRequest {
		t.Errorf("days=0 = %d, want 400", code)
	}
}

// TestSLASkipsGoneSubjectsWithoutTheirOwnTarget: a replaced pod or a finished test container
// leaves the list, unless somebody promised something about it by name.
func TestSLASkipsGoneSubjectsWithoutTheirOwnTarget(t *testing.T) {
	svc, now := seedSLA(t)
	ctx := t.Context()
	if _, err := svc.db.ExecContext(ctx, `UPDATE availability_spans SET ended_at = ? WHERE ended_at IS NULL`, formatTime(now)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "flaky"} {
		if err := svc.SetSLATarget(ctx, "e1", SubjectContainer, id, SLATargetInput{UptimeTarget: p(99)}, "op"); err != nil {
			t.Fatal(err)
		}
	}
	from, to := slaWindow(30, now)
	list, err := svc.SLA(ctx, "e1", []string{SubjectContainer}, "", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].SubjectID != "flaky" || list[0].Status != "gone" {
		t.Fatalf("list = %+v, want the one gone subject with its own target", list)
	}
}
