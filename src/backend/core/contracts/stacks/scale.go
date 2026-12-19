// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ActionScale is the history action of a replica change. A scale is not a deploy: the compose
// file does not change, so it runs no before or after hook and takes no part in the loop guards.
const ActionScale DeployAction = "scale"

// MaxScaleReplicas is the most replicas a single service may be scaled to through the contract.
const MaxScaleReplicas = 100

// The reasons a service cannot be scaled. Compose cannot run two containers under one
// container_name, and two replicas cannot both publish one host port.
const (
	RefusalContainerName = "container_name"
	RefusalFixedPorts    = "fixed_ports"
	RefusalSelf          = "self"
)

// ScaleService is one service of a stack's compose file and whether it may run as replicas.
// Refusal is empty when it may, otherwise one of the Refusal constants.
type ScaleService struct {
	Name    string
	Refusal string
}

// StackInfo is what a scaler needs to know about a managed stack.
type StackInfo struct {
	ID            string
	Name          string
	EnvironmentID string
	Services      []ScaleService
}

// ScaleRequest asks for service of a stack to run as Replicas containers. Actor names who or
// what asked and Reason is the short note the history keeps beside the change.
type ScaleRequest struct {
	StackName string
	Service   string
	Replicas  int
	Actor     string
	Reason    string
}

// Scaled is the stacks.scaled event: a service's replica count changed.
type Scaled struct {
	StackID       string
	StackName     string
	EnvironmentID string
	Service       string
	From          int
	To            int
	Actor         string
	Reason        string
}

// ScaledEvent is stacks.scaled: a service's replicas were changed and compose confirmed it.
// There is deliberately no before-hook for a scale; subscribers learn of it afterwards.
var ScaledEvent = hooks.NewEvent[Scaled]("stacks.scaled")

// ErrScaleInvalid is returned for a replica count outside 0 to MaxScaleReplicas or a request
// that names no stack or service.
var ErrScaleInvalid = errors.New("stacks: the scale request is not valid")

// ErrStackNotFound is returned when a scale names a stack McHarbor does not manage, or a service
// its compose file does not define.
var ErrStackNotFound = errors.New("stacks: no managed stack or service of that name")

// ErrScaleBusy is returned when a deploy, or a deploy waiting on its before-hook, is running for
// the stack. A scale never overlaps a deploy, so the caller tries again later.
var ErrScaleBusy = errors.New("stacks: a deploy of this stack is running")

// NotScalableError is returned for a service a scale is refused for, with the reason.
type NotScalableError struct {
	Service string
	Reason  string
}

// Error names the service and why it cannot run as replicas.
func (e *NotScalableError) Error() string {
	return fmt.Sprintf("service %q cannot be scaled: %s", e.Service, e.Reason)
}

// Scaler reads which services of a managed stack may run as replicas and changes how many do.
type Scaler interface {
	// Describe returns the managed stack called name, or nil when there is none.
	Describe(ctx context.Context, name string) (*StackInfo, error)
	// Scale runs `compose up -d --scale` for one service. It returns a *NotScalableError for a
	// service that cannot run as replicas and records the change on the stack's history.
	Scale(ctx context.Context, req ScaleRequest) error
}

// ScalerKey names the stack scaler in a module plan; the stacks module provides it.
var ScalerKey = module.NewKey[Scaler]("stacks.scaler")
