// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerting

import (
	"context"
	"sync/atomic"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// IncidentEmitter is the ITSM side of alert delivery: a channel whose plugin can open
// tickets gets a lifecycle event instead of a message.
type IncidentEmitter interface {
	ChannelType(ctx context.Context, channelID string) (string, error)
	Supports(channelType string) bool
	Emit(ctx context.Context, channelID string, ev incident.Event) error
}

// IncidentRoute is the late-bound slot for the IncidentEmitter. The alert engine is built
// long before ITSM, which needs the plugin runtime, so main.go hands both sides the same
// route and ITSM is provided into it once built. A nil or empty route routes nothing.
type IncidentRoute struct {
	emitter atomic.Pointer[IncidentEmitter]
}

// NewIncidentRoute returns an empty route.
func NewIncidentRoute() *IncidentRoute { return &IncidentRoute{} }

// Provide makes e the emitter alert delivery routes incident-capable channels to.
func (r *IncidentRoute) Provide(e IncidentEmitter) {
	if r == nil || e == nil {
		return
	}
	r.emitter.Store(&e)
}

// Emitter is the provided emitter, or nil before ITSM is provided or on a nil route.
func (r *IncidentRoute) Emitter() IncidentEmitter {
	if r == nil {
		return nil
	}
	if p := r.emitter.Load(); p != nil {
		return *p
	}
	return nil
}

// IncidentKey names the incident route in a module plan; main.go supplies it.
var IncidentKey = module.NewKey[*IncidentRoute]("alerting.incidents")
