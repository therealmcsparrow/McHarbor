// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"testing"
	"time"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
)

func widget(env, id, name string) Subject {
	return Subject{EnvironmentID: env, Type: "widget_kind", ID: id, Name: name, InstanceID: "i-" + id}
}

func TestReaderListsOpenSubjectsByNameThenID(t *testing.T) {
	database := newTestDB(t)
	svc := NewService(database)
	ctx := context.Background()
	for _, s := range []Subject{widget("e1", "b", "Zulu"), widget("e1", "a", "Alpha"), widget("e1", "c", "Alpha"), widget("e2", "x", "Other")} {
		if _, err := svc.Store().Record(ctx, s, StatusUp, "", t0); err != nil {
			t.Fatal(err)
		}
	}
	gone := widget("e1", "g", "Gone")
	if _, err := svc.Store().Record(ctx, gone, StatusUp, "", t0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Store().Close(ctx, "e1", "widget_kind", "g", gone.InstanceID, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := NewReader(svc).Subjects(ctx, "e1", "widget_kind", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []readc.Subject{{ID: "a", Name: "Alpha"}, {ID: "c", Name: "Alpha"}, {ID: "b", Name: "Zulu"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	limited, err := NewReader(svc).Subjects(ctx, "e1", "widget_kind", 1)
	if err != nil || len(limited) != 1 {
		t.Fatalf("limit ignored: %+v %v", limited, err)
	}
}

func TestReaderHealthReportsDaysAndCurrentState(t *testing.T) {
	database := newTestDB(t)
	svc := NewService(database)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s := widget("e1", "a", "Alpha")
	if _, err := svc.Store().Record(ctx, s, StatusUp, "", now.Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Store().Record(ctx, s, StatusDown, "", now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	refs := []readc.Ref{
		{Index: 3, EnvironmentID: "e1", SubjectType: "widget_kind", SubjectID: "a"},
		{Index: 7, EnvironmentID: "e1", SubjectType: "widget_kind", SubjectID: "never-seen"},
	}
	got, err := NewReader(svc).Health(ctx, refs, 30, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Index != 3 || got[1].Index != 7 {
		t.Fatalf("one result per ref in order: %+v", got)
	}
	if got[0].Current != StatusDown {
		t.Fatalf("current = %q, want down", got[0].Current)
	}
	var down int64
	for _, d := range got[0].Days {
		down += d.DownSeconds
	}
	if down != 3600 || len(got[0].Days) < 3 {
		t.Fatalf("days = %+v (down seconds %d)", got[0].Days, down)
	}
	if got[1].Current != StatusUnknown || len(got[1].Days) != 0 {
		t.Fatalf("a subject with no history must read unknown with no days: %+v", got[1])
	}
}

func TestReaderReadsGoneSubjectAsUnknown(t *testing.T) {
	database := newTestDB(t)
	svc := NewService(database)
	ctx := context.Background()
	s := widget("e1", "a", "Alpha")
	if _, err := svc.Store().Record(ctx, s, StatusUp, "", t0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Store().Close(ctx, "e1", "widget_kind", "a", s.InstanceID, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := NewReader(svc).Health(ctx, []readc.Ref{{EnvironmentID: "e1", SubjectType: "widget_kind", SubjectID: "a"}}, 30, t0.Add(2*time.Hour))
	if err != nil || got[0].Current != StatusUnknown {
		t.Fatalf("a closed span is not up now: %+v %v", got, err)
	}
}
