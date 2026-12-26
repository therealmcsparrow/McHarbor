// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
)

type fakeDir map[string]Source

func (d fakeDir) Source(kind string) (Source, bool) { s, ok := d[kind]; return s, ok }
func (d fakeDir) Sources() []Source {
	out := []Source{}
	for _, s := range d {
		out = append(out, s)
	}
	return out
}

type fakeReader struct {
	subjects []availabilityread.Subject
	health   map[string]availabilityread.Health
	sla      map[string]availabilityread.SLA
	slaCalls int
	calls    int
}

func (f *fakeReader) Subjects(_ context.Context, _, _ string, _ int) ([]availabilityread.Subject, error) {
	return f.subjects, nil
}

func (f *fakeReader) Health(_ context.Context, refs []availabilityread.Ref, _ int, _ time.Time) ([]availabilityread.Health, error) {
	f.calls++
	out := []availabilityread.Health{}
	for _, r := range refs {
		h := f.health[r.SubjectID]
		h.Index = r.Index
		out = append(out, h)
	}
	return out, nil
}

func (f *fakeReader) SLA(_ context.Context, refs []availabilityread.Ref, _ int, _ time.Time) ([]availabilityread.SLA, error) {
	f.slaCalls++
	out := []availabilityread.SLA{}
	for _, r := range refs {
		s := f.sla[r.SubjectID]
		s.Index = r.Index
		out = append(out, s)
	}
	return out, nil
}

// kindAccess allows one environment for the kinds it lists.
type kindAccess struct{ allow map[string]bool }

func (k kindAccess) CanView(_ context.Context, _, envID, kind string) (bool, error) {
	return k.allow[envID+"/"+kind], nil
}

func pluginInput(kind, ref string) PageInput {
	return PageInput{Slug: "p", Title: "T", ShowIncidents: true,
		Items: []ItemInput{{Kind: kind, EnvironmentID: "env-1", Ref: ref, DisplayName: "Guest"}}}
}

func withSources(t *testing.T) (*Service, *fakeReader) {
	t.Helper()
	svc, _ := newTestService(t)
	rd := &fakeReader{}
	svc.UsePluginSources(fakeDir{"thing": {Kind: "thing", LabelKey: "k", LabelNS: "ns", Permission: "thing.read"}}, rd)
	svc.access = kindAccess{allow: map[string]bool{"env-1/thing": true, "env-1/stack": true, "env-1/container": true}}
	return svc, rd
}

func TestWithoutAReaderNoPluginKindIsOfferedOrAccepted(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if kinds, err := svc.Sources(ctx, "u1", "env-1"); err != nil || len(kinds) != 0 {
		t.Fatalf("kinds = %+v %v", kinds, err)
	}
	if _, err := svc.Create(ctx, pluginInput("thing", "g1"), "a", "u1"); !errors.Is(err, ErrInvalidItem) {
		t.Fatalf("a plugin kind without a reader must be refused, got %v", err)
	}
	if _, err := svc.SourceSubjects(ctx, "u1", "env-1", "thing"); !errors.Is(err, ErrInvalidItem) {
		t.Fatalf("subjects without a reader: %v", err)
	}
}

func TestPluginKindNeedsItsReadKeyToPickAndSave(t *testing.T) {
	svc, rd := withSources(t)
	rd.subjects = []availabilityread.Subject{{ID: "g1", Name: "Guest one"}}
	ctx := context.Background()
	kinds, err := svc.Sources(ctx, "u1", "env-1")
	if err != nil || len(kinds) != 1 || kinds[0].Kind != "thing" || kinds[0].LabelNS != "ns" || !kinds[0].Allowed {
		t.Fatalf("kinds = %+v %v", kinds, err)
	}
	if subs, err := svc.SourceSubjects(ctx, "u1", "env-1", "thing"); err != nil || len(subs) != 1 || subs[0].ID != "g1" {
		t.Fatalf("subjects = %+v %v", subs, err)
	}
	svc.access = kindAccess{allow: map[string]bool{"env-1/container": true}}
	if kinds, err := svc.Sources(ctx, "u1", "env-1"); err != nil || len(kinds) != 1 || kinds[0].Allowed {
		t.Fatalf("a caller without the plugin's key must see its kind marked not allowed: %+v", kinds)
	}
	if _, err := svc.SourceSubjects(ctx, "u1", "env-1", "thing"); !errors.Is(err, ErrEnvironmentForbidden) {
		t.Fatalf("picker without the key: %v", err)
	}
	if _, err := svc.Create(ctx, pluginInput("thing", "g1"), "a", "u1"); !errors.Is(err, ErrEnvironmentForbidden) {
		t.Fatalf("save without the key: %v", err)
	}
	if _, err := svc.SourceSubjects(ctx, "u1", "env-1", KindContainer); !errors.Is(err, ErrInvalidItem) {
		t.Fatalf("the picker is for plugin kinds only: %v", err)
	}
}

func TestPluginItemHealthComesFromTheReaderAndNoIDsReachThePublic(t *testing.T) {
	svc, rd := withSources(t)
	ctx := context.Background()
	today := svc.now().UTC().Format("2006-01-02")
	rd.health = map[string]availabilityread.Health{
		"secret-guest-id": {Current: "degraded", Days: []availabilityread.Day{{Date: today, UpSeconds: 90, DegradedSeconds: 10}}},
	}
	p, err := svc.Create(ctx, pluginInput("thing", "secret-guest-id"), "a", "u1")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := svc.Preview(ctx, p.ID, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if rd.calls != 1 || len(pub.Components) != 1 || pub.Components[0].State != StateDegraded || pub.Components[0].UptimePercent == nil {
		t.Fatalf("preview = %+v (reader calls %d)", pub, rd.calls)
	}
	raw, _ := json.Marshal(pub) //nolint:errcheck // a plain struct always marshals
	for _, leak := range []string{"secret-guest-id", "env-1", "thing"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("public body leaks %q: %s", leak, raw)
		}
	}
}

func TestPluginItemOfAnUninstalledPluginRendersUnknownAndSurvivesAnEdit(t *testing.T) {
	svc, rd := withSources(t)
	ctx := context.Background()
	p, err := svc.Create(ctx, pluginInput("thing", "g1"), "a", "u1")
	if err != nil {
		t.Fatal(err)
	}
	svc.UsePluginSources(fakeDir{}, rd)
	rd.calls = 0
	pub, err := svc.Preview(ctx, p.ID, "u1")
	if err != nil || pub.Components[0].State != StateUnknown || rd.calls != 0 {
		t.Fatalf("an uninstalled plugin's item must read unknown without a reader call: %+v %v (calls %d)", pub, err, rd.calls)
	}
	in := pluginInput("thing", "g1")
	in.Title = "Renamed"
	svc.access = allowAll{}
	if _, _, err := svc.Update(ctx, p.ID, in, "u1"); err != nil {
		t.Fatalf("the stored item must survive an edit: %v", err)
	}
	other := pluginInput("thing", "g2")
	if _, _, err := svc.Update(ctx, p.ID, other, "u1"); !errors.Is(err, ErrInvalidItem) {
		t.Fatalf("a new item of an uninstalled kind must be refused: %v", err)
	}
}

type allowAll struct{}

func (allowAll) CanView(context.Context, string, string, string) (bool, error) { return true, nil }

func TestPluginHealthMapsSecondsOntoDaySamples(t *testing.T) {
	h := pluginHealth(availabilityread.Health{Index: 2, Current: "up", Days: []availabilityread.Day{
		{Date: "2026-12-01", UpSeconds: 60, DegradedSeconds: 20, DownSeconds: 20},
		{Date: "2026-12-02"},
	}})
	if h.Index != 2 || h.Current != "up" || len(h.Days) != 1 {
		t.Fatalf("h = %+v", h)
	}
	if d := h.Days[0]; d.Samples != 100 || d.Running != 80 || d.Unhealthy != 20 {
		t.Fatalf("day = %+v", d)
	}
}

func TestRBACAccessAsksForThePluginsOwnKey(t *testing.T) {
	a := rbacEnvAccess{sources: fakeDir{"thing": {Kind: "thing", Permission: "thing.read"}}}
	if got := a.permFor("thing"); got != "thing.read" {
		t.Fatalf("declared kind asks for %q", got)
	}
	if got := a.permFor("gone"); got != permAvailabilityView {
		t.Fatalf("an uninstalled plugin's kind falls back to availability.view, got %q", got)
	}
	if a.permFor(KindStack) != "stacks.view" || a.permFor(KindContainer) != "containers.view" {
		t.Fatal("host kinds keep their own keys")
	}
}
