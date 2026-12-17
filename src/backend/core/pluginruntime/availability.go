// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"errors"
	"time"

	availabilityc "github.com/therealmcsparrow/mcharbor/core/contracts/availability"
)

// ErrNoAvailabilityRecorder is what a plugin's availability report returns on a host that
// wired no recorder, so the report fails visibly instead of being dropped.
var ErrNoAvailabilityRecorder = errors.New("pluginruntime: no availability recorder is wired")

// The methods below are the second, asserted interface on the Lifecycle handle: a plugin
// declares an interface with these exact builtin-typed signatures and type-asserts it, so
// the shared LifecycleHandle and every built .so stay untouched. The host stamps the slug.

// AvailabilityActive reports whether this node records the plugin's reports now; a plugin
// skips its poll when it does not, because the cluster's reconcile leader reports instead.
func (a *lifecycleAdapter) AvailabilityActive() bool {
	return a != nil && a.avail != nil && a.avail.Accepting()
}

// RecordAvailability records one observation of a subject the plugin declared.
func (a *lifecycleAdapter) RecordAvailability(ctx context.Context, environmentID, subjectType, subjectID, subjectName, groupKey, status, detail string, at time.Time) error {
	if a == nil || a.avail == nil {
		return ErrNoAvailabilityRecorder
	}
	return a.avail.RecordFromPlugin(ctx, a.slug, availabilityc.PluginReport{
		EnvironmentID: environmentID, SubjectType: subjectType, SubjectID: subjectID,
		SubjectName: subjectName, GroupKey: groupKey, Status: status, Detail: detail, At: at,
	})
}

// ReconcileAvailability closes the open spans of the plugin's subjects of subjectType in
// environmentID whose id starts with scope and is not in present; the plugin calls it
// after a complete list of that scope.
func (a *lifecycleAdapter) ReconcileAvailability(ctx context.Context, environmentID, subjectType, scope string, present []string, at time.Time) error {
	if a == nil || a.avail == nil {
		return ErrNoAvailabilityRecorder
	}
	return a.avail.ReconcileFromPlugin(ctx, a.slug, environmentID, subjectType, scope, present, at)
}

// ReconcileAvailabilityScopes closes the plugin's open spans of subjectType under every
// (environment, scope) it no longer reports; live is the full set it still does.
func (a *lifecycleAdapter) ReconcileAvailabilityScopes(ctx context.Context, subjectType string, live map[string][]string, at time.Time) error {
	if a == nil || a.avail == nil {
		return ErrNoAvailabilityRecorder
	}
	return a.avail.ReconcileScopesFromPlugin(ctx, a.slug, subjectType, live, at)
}

// MarkAvailabilityUnknown turns the plugin's open spans within scope unknown, for a source
// it cannot read right now.
func (a *lifecycleAdapter) MarkAvailabilityUnknown(ctx context.Context, environmentID, subjectType, scope, detail string, at time.Time) error {
	if a == nil || a.avail == nil {
		return ErrNoAvailabilityRecorder
	}
	return a.avail.MarkUnknownFromPlugin(ctx, a.slug, environmentID, subjectType, scope, detail, at)
}
