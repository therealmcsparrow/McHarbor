// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerting

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

type stubEmitter struct{}

func (stubEmitter) ChannelType(context.Context, string) (string, error) { return "", nil }
func (stubEmitter) Supports(string) bool                                { return true }
func (stubEmitter) Emit(context.Context, string, incident.Event) error  { return nil }

// TestIncidentRouteIsLateBoundAndNilSafe checks the route answers nil before ITSM is
// provided and on a nil route, the provided emitter after, and ignores a nil Provide.
func TestIncidentRouteIsLateBoundAndNilSafe(t *testing.T) {
	var none *IncidentRoute
	none.Provide(stubEmitter{})
	if none.Emitter() != nil {
		t.Fatal("a nil route returned an emitter")
	}
	r := NewIncidentRoute()
	if r.Emitter() != nil {
		t.Fatal("an empty route returned an emitter")
	}
	r.Provide(nil)
	if r.Emitter() != nil {
		t.Fatal("a nil Provide installed something")
	}
	r.Provide(stubEmitter{})
	if _, ok := r.Emitter().(stubEmitter); !ok {
		t.Fatal("the provided emitter is not returned")
	}
}
