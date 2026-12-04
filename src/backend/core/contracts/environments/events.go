// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import "github.com/therealmcsparrow/mcharbor/core/hooks"

// Deleted is published after an environment row was deleted; the rows that reference it
// are already gone by foreign-key cascade, so subscribers drop only in-memory state.
type Deleted struct {
	ID string
}

// Merged is published after a merge committed: every row of SourceID now belongs to
// TargetID, and in-memory state keyed by SourceID is stale.
type Merged struct {
	SourceID string
	TargetID string
}

// DeletedEvent is the environment.deleted domain event; the environments module publishes it.
var DeletedEvent = hooks.NewEvent[Deleted]("environment.deleted")

// MergedEvent is the environment.merged domain event; the environments module publishes it.
var MergedEvent = hooks.NewEvent[Merged]("environment.merged")
