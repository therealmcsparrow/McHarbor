// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ActionSleep and ActionWake are the history actions of a stack put to sleep for want of requests
// and of one started again. Neither is a deploy: the compose file does not change, so neither runs
// a deploy hook nor counts towards the loop guards.
const (
	ActionSleep DeployAction = "sleep"
	ActionWake  DeployAction = "wake"
)

// ErrStackIsSelf is returned when a sleep or wake names the stack that runs McHarbor: stopping it
// would stop the process that is meant to wake it.
var ErrStackIsSelf = errors.New("stacks: the stack runs McHarbor itself")

// PowerRequest asks for a managed stack to be stopped or started. Actor names who or what asked and
// Reason is the short note the history keeps beside the change.
type PowerRequest struct {
	StackName string
	Actor     string
	Reason    string
}

// Power is the stacks.slept and stacks.woke event: a stack's containers were stopped or started.
type Power struct {
	StackID       string
	StackName     string
	EnvironmentID string
	Actor         string
	Reason        string
}

// SleptEvent is stacks.slept: every container of a stack was stopped because nobody used it.
var SleptEvent = hooks.NewEvent[Power]("stacks.slept")

// WokeEvent is stacks.woke: a sleeping stack's containers were started again. It is published once
// the stack is free, so a subscriber may scale it at once.
var WokeEvent = hooks.NewEvent[Power]("stacks.woke")

// Sleeper stops a managed stack's containers without removing them and starts them again. Both
// share the deploy busy flag, so they return ErrScaleBusy while a deploy or a scale runs.
type Sleeper interface {
	// Sleep runs `compose stop` and records it on the history. It returns ErrStackIsSelf for the
	// stack that runs McHarbor and ErrStackNotFound for a stack McHarbor does not manage.
	Sleep(ctx context.Context, req PowerRequest) error
	// Wake runs `compose start` and records it on the history.
	Wake(ctx context.Context, req PowerRequest) error
	// Running reports how many of the stack's containers run, so a caller can tell an awake stack
	// from a stopped one without listing containers itself.
	Running(ctx context.Context, name string) (int, error)
	// Ready reports whether the stack has a running container and none of its running containers
	// is still starting or failing its healthcheck, so a wake is not reported before the app is up.
	Ready(ctx context.Context, name string) (bool, error)
}

// SleeperKey names the stack sleeper in a module plan; the stacks module provides it.
var SleeperKey = module.NewKey[Sleeper]("stacks.sleeper")
