// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot_test

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

type stubParticipant struct {
	kind string
	list []dataroot.Workload
	err  error
}

func (p stubParticipant) Kind() string { return p.kind }
func (p stubParticipant) List(context.Context, string, string) ([]dataroot.Workload, error) {
	return p.list, p.err
}
func (stubParticipant) Stop(context.Context, string, dataroot.Workload) error { return nil }
func (stubParticipant) Repoint(context.Context, string, dataroot.Workload, string, string) error {
	return nil
}
func (stubParticipant) Start(context.Context, string, dataroot.Workload) error { return nil }
func (stubParticipant) Healthy(context.Context, string, dataroot.Workload) (bool, error) {
	return true, nil
}

func TestListWorkloadsWithNoParticipantsListsNothing(t *testing.T) {
	got, err := dataroot.ListWorkloads(t.Context(), nil, "env-1", "/srv/data")
	if err != nil || len(got) != 0 {
		t.Fatalf("no participants must list nothing, got %v, %v", got, err)
	}
	got, err = dataroot.ListWorkloads(t.Context(), []dataroot.Participant{nil, nil}, "env-1", "/srv/data")
	if err != nil || len(got) != 0 {
		t.Fatalf("absent (nil) participants must be skipped, got %v, %v", got, err)
	}
}

func TestListWorkloadsKeepsParticipantOrderAndStampsKind(t *testing.T) {
	stacks := stubParticipant{kind: "stack", list: []dataroot.Workload{{Ref: "s1", Name: "web", Movable: true}}}
	containers := stubParticipant{kind: "container", list: []dataroot.Workload{{Ref: "c1", Name: "db", Movable: true}, {Ref: "c2", Name: "x"}}}
	got, err := dataroot.ListWorkloads(t.Context(), []dataroot.Participant{stacks, nil, containers}, "env-1", "/srv/data")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Ref != "s1" || got[1].Ref != "c1" || got[2].Ref != "c2" {
		t.Fatalf("order drifted: %+v", got)
	}
	if got[0].Kind != "stack" || got[1].Kind != "container" {
		t.Fatalf("an empty Kind must be stamped from the participant: %+v", got)
	}
}

func TestListWorkloadsNamesTheFailingParticipant(t *testing.T) {
	boom := errors.New("boom")
	_, err := dataroot.ListWorkloads(t.Context(), []dataroot.Participant{stubParticipant{kind: "stack", err: boom}}, "env-1", "/srv/data")
	if !errors.Is(err, boom) {
		t.Fatalf("want the participant's error, got %v", err)
	}
}

func TestParticipantKeysAreDistinctAndRequiredMeansNamedError(t *testing.T) {
	if dataroot.StacksParticipantKey.Name() == dataroot.ContainersParticipantKey.Name() {
		t.Fatal("the two participant keys must not collide")
	}
	h := module.NewHost()
	if err := h.Add(module.New("engine", func(r module.Registrar) error {
		module.Require(r, dataroot.StacksParticipantKey)
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	_, err := h.Plan()
	var missing *module.MissingProviderError
	if !errors.As(err, &missing) {
		t.Fatalf("want *MissingProviderError, got %v", err)
	}
}

func TestOptionalParticipantsBootWithoutProviders(t *testing.T) {
	h := module.NewHost()
	var ps []dataroot.Participant
	if err := h.Add(module.New("engine", func(r module.Registrar) error {
		module.Optional(r, dataroot.StacksParticipantKey)
		module.Optional(r, dataroot.ContainersParticipantKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			for _, k := range []*module.Key[dataroot.Participant]{dataroot.StacksParticipantKey, dataroot.ContainersParticipantKey} {
				if p, ok := module.Lookup(s, k); ok {
					ps = append(ps, p)
				}
			}
			return nil
		})
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(t.Context()); err != nil {
		t.Fatalf("optional participants must boot with none provided: %v", err)
	}
	got, err := dataroot.ListWorkloads(t.Context(), ps, "env-1", "/srv/data")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

// TestNotMovableReasonsAreOneClosedSet holds the reason keys the move sheet labels: every key is
// listed once, and the wire strings never drift from what the frontend translates.
func TestNotMovableReasonsAreOneClosedSet(t *testing.T) {
	want := []string{
		"compose_project", "named_volume", "binds_root", "multiple_folders", "shared_folder",
		"reserved_folder", "invalid_folder", "no_folder", "target_exists", "compose_unparsed",
		"compose_include", "compose_interpolated", "mcharbor_container", "agent_container",
		"auto_remove", "bind_options", "mount_unsupported",
	}
	if len(dataroot.NotMovableReasons) != len(want) {
		t.Fatalf("NotMovableReasons has %d keys, want %d: %v", len(dataroot.NotMovableReasons), len(want), dataroot.NotMovableReasons)
	}
	seen := map[string]bool{}
	for i, r := range dataroot.NotMovableReasons {
		if r != want[i] {
			t.Errorf("reason %d = %q, want %q", i, r, want[i])
		}
		if seen[r] {
			t.Errorf("reason %q listed twice", r)
		}
		seen[r] = true
	}
	if dataroot.ReasonComposeProject != "compose_project" || dataroot.ReasonMountUnsupported != "mount_unsupported" {
		t.Fatal("reason constants drifted from their wire strings")
	}
}
