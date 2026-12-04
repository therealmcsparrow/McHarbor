// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"errors"
	"testing"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
)

type fakeThresholds struct {
	w, c float64
	err  error
}

func (f fakeThresholds) HostFSThresholds(context.Context, string) (float64, float64, error) {
	return f.w, f.c, f.err
}

func TestThresholdAdapterPassesValuesAndZeroesOnError(t *testing.T) {
	w, c := (hostFSThresholds{src: fakeThresholds{w: 70, c: 90}}).HostFSThresholds(context.Background(), "e1")
	if w != 70 || c != 90 {
		t.Fatalf("got %v/%v", w, c)
	}
	w, c = (hostFSThresholds{src: fakeThresholds{w: 70, c: 90, err: errors.New("db")}}).HostFSThresholds(context.Background(), "e1")
	if w != 0 || c != 0 {
		t.Fatalf("a failed lookup must fall back to metrics defaults (0/0), got %v/%v", w, c)
	}
}

// TestWireHostFSThresholdsHandsTheRulesToTheSetter: the setter (metrics) receives
// a source that reads this service's rules.
func TestWireHostFSThresholdsHandsTheRulesToTheSetter(t *testing.T) {
	var got alertingc.ThresholdSource
	WireHostFSThresholds(&Service{}, func(src alertingc.ThresholdSource) { got = src })
	if got == nil {
		t.Fatal("no threshold source was installed")
	}
}

// TestNewEngineDepsMayLeaveSourcesOut: absent sources stay nil, which the engine reads as "skip".
func TestNewEngineDepsMayLeaveSourcesOut(t *testing.T) {
	d := NewEngineDeps(nil, nil, nil, nil)
	if d.Metrics != nil || d.HostFS != nil || d.HostFSHealth != nil || d.Containers != nil || d.SystemInfo != nil {
		t.Fatalf("absent sources must stay nil, got %+v", d)
	}
}
