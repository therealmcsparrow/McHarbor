// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// MoveActivity reports what a running data-root move holds on an environment, so an environment
// migration never starts on top of one; the data-root participant refuses the reverse.
type MoveActivity interface {
	// MovingWorkloads returns the workloads (Kind, Ref, Name) of every running data-root move on envID.
	MovingWorkloads(ctx context.Context, envID string) ([]Workload, error)
}

// MoveActivityKey names the move activity in a module plan; the dataroot module provides it.
var MoveActivityKey = module.NewKey[MoveActivity]("dataroot.move_activity")
