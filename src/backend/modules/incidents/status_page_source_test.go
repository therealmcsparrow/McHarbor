// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package incidents

import (
	"context"
	"testing"
	"time"

	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
)

// TestStatusPageIncidentsMatchEveryKindAPageCanList: a container by name, a stack by name, and a
// service a plugin declares by the subject type and id the plugin raised the incident against.
// A VM and a container that share a name never answer for each other.
func TestStatusPageIncidentsMatchEveryKindAPageCanList(t *testing.T) {
	database := openDB(t)
	if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES ('e2', 'staging')`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	stamp := now.Add(-time.Hour).Format(time.RFC3339)
	store := &Store{db: database, now: func() time.Time { return now }}
	ctx := context.Background()
	for _, in := range []Incident{
		{EnvID: "e1", SubjectType: "container", SubjectName: "web", StackName: "shop", Signal: "crash_loop"},
		{EnvID: "e1", SubjectType: "virtual_machine", SubjectName: "web", SubjectID: "vm-1", Source: "kvm", Signal: "vm_crashed"},
		{EnvID: "e1", SubjectType: "pod", SubjectName: "api", SubjectID: "pod-9", Source: "k8s", Signal: "pod_failed"},
	} {
		in.SignalCount, in.FirstSignalAt, in.LastSignalAt = 1, stamp, stamp
		if _, err := store.Open(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	targets := []spc.Target{
		{Index: 0, Kind: spc.KindContainer, EnvironmentID: "e1", Ref: "web"},
		{Index: 1, Kind: spc.KindStack, EnvironmentID: "e1", Ref: "shop"},
		{Index: 2, Kind: "virtual_machine", EnvironmentID: "e1", Ref: "vm-1"},
		{Index: 3, Kind: "pod", EnvironmentID: "e1", Ref: "pod-9"},
		{Index: 4, Kind: "virtual_machine", EnvironmentID: "e1", Ref: "vm-2"},
		{Index: 5, Kind: "pod", EnvironmentID: "e2", Ref: "pod-9"},
		{Index: 6, Kind: "pod", EnvironmentID: "e1", Ref: "vm-1"},
		{Index: 7, Kind: "virtual_machine", EnvironmentID: "e1", Ref: "web"},
	}
	got, err := NewStatusPageSource(database).Incidents(ctx, targets, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	hit := map[int]int{}
	for _, in := range got {
		hit[in.Index]++
	}
	for _, index := range []int{0, 1, 2, 3} {
		if hit[index] != 1 {
			t.Errorf("target %d (%v) matched %d incidents, want 1", index, targets[index], hit[index])
		}
	}
	for _, index := range []int{4, 5, 6, 7} {
		if hit[index] != 0 {
			t.Errorf("target %d (%v) matched %d incidents, want none: wrong id, environment, subject type or name", index, targets[index], hit[index])
		}
	}
}
