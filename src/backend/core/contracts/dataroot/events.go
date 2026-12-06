// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import "github.com/therealmcsparrow/mcharbor/core/hooks"

// Changed is published after a root is committed (set, cleared or moved) and again as a replay
// at start-up; Reason says which, and Delegated names plugins that apply the move themselves.
type Changed struct {
	EnvironmentID string
	DataRoot      string
	PreviousRoot  string
	MoveID        string
	Reason        string
	Delegated     []string
}

// ChangedEvent is the environment.data_root_changed domain event; the dataroot module publishes it.
var ChangedEvent = hooks.NewEvent[Changed]("environment.data_root_changed")
