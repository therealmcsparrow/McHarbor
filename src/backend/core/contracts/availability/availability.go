// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package availability is the contract through which the plugin host hands a plugin's
// availability reports to the module that stores them, without importing that module.
//
// Layer: platform.
package availability

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// PluginReport is one observation a plugin makes of a subject it owns, such as a pod.
// Status is one of up, degraded, down or unknown; Detail is the plugin's own word for it.
type PluginReport struct {
	EnvironmentID string
	SubjectType   string
	SubjectID     string
	SubjectName   string
	GroupKey      string
	Status        string
	Detail        string
	At            time.Time
}

// PluginRecorder stores what a plugin reports. slug is the reporting plugin, so the
// recorder can refuse a subject type that plugin did not declare. scope is a subject-id
// prefix the plugin owns (a cluster), so one source never closes another's subjects.
type PluginRecorder interface {
	RecordFromPlugin(ctx context.Context, slug string, report PluginReport) error
	// ReconcileFromPlugin closes the open spans of subjectType in environmentID within scope
	// whose subject is not in present, for subjects that vanished between two reports.
	ReconcileFromPlugin(ctx context.Context, slug, environmentID, subjectType, scope string, present []string, at time.Time) error
	// ReconcileScopesFromPlugin closes the open spans of subjectType under any (environment,
	// scope) the plugin no longer reports; live maps an environment to the scopes it still does.
	ReconcileScopesFromPlugin(ctx context.Context, slug, subjectType string, live map[string][]string, at time.Time) error
	// MarkUnknownFromPlugin turns the open spans within scope unknown, for a source the
	// plugin cannot read right now.
	MarkUnknownFromPlugin(ctx context.Context, slug, environmentID, subjectType, scope, detail string, at time.Time) error
	// Accepting reports whether this node records plugin reports now: only the cluster's
	// reconcile leader does, so each node's poller does not write the same history twice.
	Accepting() bool
}

// RecorderKey names the recorder in a module plan; the availability module provides it.
var RecorderKey = module.NewKey[PluginRecorder]("availability.plugin_recorder")
