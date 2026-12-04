// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"context"
	"errors"
	"testing"
	"time"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

type fakeHostFS struct {
	usage  HostFSUsage
	status HostFSStatus
	err    error
}

func (f fakeHostFS) HostFS(context.Context, string) (HostFSUsage, error) {
	return f.usage, f.err
}

func (f fakeHostFS) HostFSStatus(context.Context, string) (HostFSStatus, error) {
	return f.status, f.err
}

func TestAlertHostFSMapsUsageAndKeepsErrors(t *testing.T) {
	a := &AlertSource{fs: fakeHostFS{usage: HostFSUsage{Path: "/", Total: 100, Used: 97}}}
	got, err := a.HostFS(context.Background(), "e1")
	if err != nil || got.Path != "/" || got.Total != 100 || got.Used != 97 {
		t.Fatalf("got %+v, %v", got, err)
	}
	boom := errors.New("agent offline")
	if _, err := (&AlertSource{fs: fakeHostFS{err: boom}}).HostFS(context.Background(), "e1"); !errors.Is(err, boom) {
		t.Fatalf("error must pass through, got %v", err)
	}
}

func TestAlertHostFSHealthMapsStateReasonAndLastSeen(t *testing.T) {
	seen := time.Date(2026, 10, 21, 8, 0, 0, 0, time.UTC)
	a := &AlertSource{fs: fakeHostFS{status: HostFSStatus{
		State: HostFSStateStale, Reason: HostFSReasonAgentOffline, LastSeen: &seen,
	}}}
	got, err := a.HostFSHealth(context.Background(), "e1")
	if err != nil {
		t.Fatal(err)
	}
	if got.State != alertingc.HostFSStateStale || got.Reason != "agent_offline" || !got.LastSeen.Equal(seen) {
		t.Fatalf("got %+v", got)
	}
}

func TestAlertHostFSHealthNeverSeenHasZeroLastSeen(t *testing.T) {
	a := &AlertSource{fs: fakeHostFS{status: HostFSStatus{State: HostFSStateUnknown}}}
	got, err := a.HostFSHealth(context.Background(), "e1")
	if err != nil || got.State != alertingc.HostFSStateUnknown || !got.LastSeen.IsZero() {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestHostFSStateConstantsAgree(t *testing.T) {
	pairs := [][2]string{
		{HostFSStateOK, alertingc.HostFSStateOK},
		{HostFSStateStale, alertingc.HostFSStateStale},
		{HostFSStateUnknown, alertingc.HostFSStateUnknown},
		{HostFSStateUnsupported, alertingc.HostFSStateUnsupported},
	}
	for _, p := range pairs {
		if p[0] != p[1] {
			t.Fatalf("metrics %q and the alerting contract %q drifted", p[0], p[1])
		}
	}
}

// TestSubscribeEnvironmentInvalidationHandlesBothEvents: environment.merged runs onMerge
// once and forgets the merged-away host disk reading; environment.deleted forgets the
// deleted one. A nil bus refuses the subscription by name rather than dropping it.
func TestSubscribeEnvironmentInvalidationHandlesBothEvents(t *testing.T) {
	if err := SubscribeEnvironmentInvalidation(nil); !errors.Is(err, hooks.ErrNoBus) {
		t.Fatalf("nil bus: %v, want hooks.ErrNoBus", err)
	}
	bus := hooks.NewBus()
	dropped := 0
	if err := SubscribeEnvironmentInvalidation(bus, func() { dropped++ }); err != nil {
		t.Fatal(err)
	}
	resetHostFSTracker()
	t.Cleanup(resetHostFSTracker)
	recordHostFSKey("env-src", HostFSUsage{}, nil)
	recordHostFSKey("env-gone", HostFSUsage{}, nil)
	hooks.Publish(bus, envc.MergedEvent, envc.Merged{SourceID: "env-src", TargetID: "env-tgt"})
	hooks.Publish(bus, envc.DeletedEvent, envc.Deleted{ID: "env-gone"})
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if dropped != 1 {
		t.Fatalf("environment.merged ran onMerge %d times, want 1", dropped)
	}
	if n := hostFSTrackedCount(); n != 0 {
		t.Errorf("tracker holds %d after both events, want 0", n)
	}
}
