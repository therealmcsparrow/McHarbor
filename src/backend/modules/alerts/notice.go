// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"github.com/therealmcsparrow/mcharbor/core/alertnotice"
	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// AlertNotice is one alert state change as a notification sink sees it; it is
// core/alertnotice's Notice so a sink renders it without importing alerts.
type AlertNotice = alertnotice.Notice

// SourceContainer is the source type of alerts whose subject is a container.
const SourceContainer = sourceContainer

// EngineOption configures an Engine at construction.
type EngineOption func(*Engine)

// WithBus makes the engine publish every alert state change as alert.state_changed on b,
// for sinks such as push; it never blocks the evaluation loop.
func WithBus(b *hooks.Bus) EngineOption { return func(e *Engine) { e.bus = b } }

// WithIncidents gives delivery the late-bound ITSM route; nil routes no channel to ITSM.
func WithIncidents(r *alertingc.IncidentRoute) EngineOption {
	return func(e *Engine) { e.notifier.incidents = r }
}
