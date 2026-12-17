// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	availabilityc "github.com/therealmcsparrow/mcharbor/core/contracts/availability"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// ErrPluginReport refuses a plugin report the host will not store: a subject type the
// plugin did not declare, a host subject type, or a malformed report.
var ErrPluginReport = errors.New("availability: plugin report refused")

// ErrNotLeader refuses a plugin report on a node that is not the reconcile leader; the
// leader's poller reports the same subjects, so nothing is lost.
var ErrNotLeader = errors.New("availability: this node does not record plugin reports")

// maxSubjectLen bounds a plugin-supplied id or name, so a report cannot bloat the table.
const maxSubjectLen = 255

// PluginBridge is the recorder the plugin host hands to plugins. It never names a plugin:
// which plugin may record which subject type is read from its availability-source declaration.
type PluginBridge struct {
	store *Store
	caps  *plugincaps.Registry
	// leader reports whether this node holds the reconcile lease; nil means a single node.
	leader func() bool
}

// NewPluginBridge returns the bridge over store, reading declarations from caps and
// accepting reports only while leader says this node is the reconcile leader.
func NewPluginBridge(store *Store, caps *plugincaps.Registry, leader func() bool) *PluginBridge {
	return &PluginBridge{store: store, caps: caps, leader: leader}
}

var _ availabilityc.PluginRecorder = (*PluginBridge)(nil)

// Accepting reports whether this node records plugin reports now.
func (b *PluginBridge) Accepting() bool { return b.leader == nil || b.leader() }

// declared checks that slug declared subjectType, that it is not a host type, and that
// this node records reports.
func (b *PluginBridge) declared(slug, subjectType string) error {
	if subjectType == SubjectContainer || subjectType == SubjectEnvironment {
		return fmt.Errorf("%w: %q is a host subject type", ErrPluginReport, subjectType)
	}
	c, ok := b.caps.AvailabilitySource(subjectType)
	if !ok || c.Plugin != slug {
		return fmt.Errorf("%w: %s did not declare subject type %q", ErrPluginReport, slug, subjectType)
	}
	if !b.Accepting() {
		return ErrNotLeader
	}
	return nil
}

// RecordFromPlugin stores one report as a span transition.
func (b *PluginBridge) RecordFromPlugin(ctx context.Context, slug string, r availabilityc.PluginReport) error {
	if err := b.declared(slug, r.SubjectType); err != nil {
		return err
	}
	if !validStatus(r.Status) {
		return fmt.Errorf("%w: status %q", ErrPluginReport, r.Status)
	}
	if r.EnvironmentID == "" || r.SubjectID == "" || len(r.SubjectID) > maxSubjectLen || len(r.SubjectName) > maxSubjectLen ||
		len(r.GroupKey) > maxSubjectLen || len(r.Detail) > maxSubjectLen {
		return fmt.Errorf("%w: environment and subject id are required and bounded", ErrPluginReport)
	}
	at := r.At
	if at.IsZero() {
		at = time.Now()
	}
	sub := Subject{EnvironmentID: r.EnvironmentID, Type: r.SubjectType, ID: r.SubjectID, Name: r.SubjectName, GroupKey: r.GroupKey}
	_, err := b.store.Record(ctx, sub, r.Status, r.Detail, at)
	return err
}

// scoped checks the environment and scope every bulk call needs.
func scoped(environmentID, scope string) error {
	if environmentID == "" {
		return fmt.Errorf("%w: environment is required", ErrPluginReport)
	}
	if scope == "" || len(scope) > maxSubjectLen || !strings.HasSuffix(scope, "/") {
		return fmt.Errorf("%w: scope must be a subject-id prefix ending in /", ErrPluginReport)
	}
	return nil
}

// ReconcileFromPlugin closes the spans of the plugin's subjects within scope that it no
// longer lists.
func (b *PluginBridge) ReconcileFromPlugin(ctx context.Context, slug, environmentID, subjectType, scope string, present []string, at time.Time) error {
	if err := b.declared(slug, subjectType); err != nil {
		return err
	}
	if err := scoped(environmentID, scope); err != nil {
		return err
	}
	set := make(map[string]bool, len(present))
	for _, id := range present {
		set[id] = true
	}
	if at.IsZero() {
		at = time.Now()
	}
	if _, err := b.store.CloseMissingIn(ctx, environmentID, subjectType, scope, set, at); err != nil {
		return err
	}
	return b.store.ConfirmIn(ctx, environmentID, subjectType, scope, at)
}

// ReconcileScopesFromPlugin closes the spans under every (environment, scope) of the
// plugin's subject type it no longer reports: a source deleted, unlinked or moved to
// another environment. Every scope must be well formed, or nothing is closed.
func (b *PluginBridge) ReconcileScopesFromPlugin(ctx context.Context, slug, subjectType string, live map[string][]string, at time.Time) error {
	if err := b.declared(slug, subjectType); err != nil {
		return err
	}
	for env, scopes := range live {
		for _, sc := range scopes {
			if err := scoped(env, sc); err != nil {
				return err
			}
		}
	}
	if at.IsZero() {
		at = time.Now()
	}
	_, err := b.store.CloseScopesNotIn(ctx, subjectType, live, at)
	return err
}

// MarkUnknownFromPlugin turns the plugin's open spans within scope unknown, for a source
// it cannot read.
func (b *PluginBridge) MarkUnknownFromPlugin(ctx context.Context, slug, environmentID, subjectType, scope, detail string, at time.Time) error {
	if err := b.declared(slug, subjectType); err != nil {
		return err
	}
	if err := scoped(environmentID, scope); err != nil {
		return err
	}
	if len(detail) > maxSubjectLen {
		return fmt.Errorf("%w: detail is bounded", ErrPluginReport)
	}
	if at.IsZero() {
		at = time.Now()
	}
	return b.store.MarkUnknownIn(ctx, environmentID, subjectType, scope, detail, at)
}
