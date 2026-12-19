// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// MigratableStack is a managed stack an environment move can carry: its record and how it runs.
type MigratableStack struct {
	ID            string
	Name          string
	EnvironmentID string
	// Orchestrator is "compose" or "swarm"; only a compose stack moves.
	Orchestrator string
}

// ErrRehomeMismatch is returned when the stack is not in the environment the caller named, so a
// stale plan never moves a stack someone else already moved.
var ErrRehomeMismatch = errors.New("stacks: the stack is not in the expected environment")

// ErrStackMigrating is a deploy, scale, sleep or wake refused because an environment migration holds
// the stack. Scale, sleep and wake wrap it together with ErrScaleBusy, so a caller that waits out a
// busy stack (the autoscaler, the sleep controller) simply tries again later.
var ErrStackMigrating = errors.New("stacks: the stack is being moved to another host")

// Rehomer moves a managed stack's record between environments for an environment migration.
type Rehomer interface {
	// MigratableStacks lists the managed stacks recorded in envID.
	MigratableStacks(ctx context.Context, envID string) ([]MigratableStack, error)
	// Hold takes the stack for the whole move, on this node and in the database every node reads, so
	// no deploy, GitOps push, schedule, restart, autoscaler, sleep or wake starts either copy meanwhile;
	// it fails with ErrScaleBusy while one of those runs or another holder has it. holder names the
	// migration, and the same holder may take it again after a restart. Release gives it back and is
	// safe to call twice.
	Hold(ctx context.Context, name, holder string) error
	Release(ctx context.Context, name, holder string)
	// Stop runs compose stop on the stack's environment; containers and volumes are kept.
	Stop(ctx context.Context, ref Ref) error
	// Rehome changes the stack's environment from one to the other in one transaction, with its
	// stack-scoped secrets and secret references; id and name are kept.
	Rehome(ctx context.Context, name, from, to string) error
	// Up runs compose up -d on the stack's recorded environment, which must be ref's. It is not a
	// deploy (the compose file is unchanged), so it runs no deploy hook and is allowed while held.
	Up(ctx context.Context, ref Ref) error
}

// RehomerKey names the stack rehomer in a module plan; the stacks module provides it.
var RehomerKey = module.NewKey[Rehomer]("stacks.rehomer")
