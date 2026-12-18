// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// DeployAction names what started a stack deploy.
type DeployAction string

// The ways a stack deploy starts. ActionWebhookRedeploy is a redeploy an automation asks for,
// which today is the post-build redeploy of the stacks that use a freshly built image.
const (
	ActionCreate          DeployAction = "create"
	ActionUp              DeployAction = "up"
	ActionUpdate          DeployAction = "update"
	ActionReinstall       DeployAction = "reinstall"
	ActionRestart         DeployAction = "restart"
	ActionGitRedeploy     DeployAction = "git_redeploy"
	ActionWebhookRedeploy DeployAction = "webhook_redeploy"
	// ActionWorkflow is a deploy a workflow's stack-deploy node asked for.
	ActionWorkflow DeployAction = "workflow"
)

// CodeStackInOtherEnvironment is the i18n code of the refusal StackElsewhereError carries. Its
// message takes two arguments, the stack's name and the name of the environment it lives in.
const CodeStackInOtherEnvironment = "err.stack.in_other_environment"

// StackElsewhereError is returned when a stack of that name already lives in another environment.
// Stack names are unique across environments (every /stacks/{name} route and permission check
// addresses a stack by name alone), so an owned or workflow deploy of the name to a second
// environment is refused: nothing is created, redeployed or taken down in either one.
type StackElsewhereError struct {
	Name            string
	EnvironmentID   string
	EnvironmentName string
}

// Error names the stack and the environment it lives in.
func (e *StackElsewhereError) Error() string {
	return fmt.Sprintf("a stack named %q already exists in the environment %q. Stack names are unique across environments, "+
		"so nothing was deployed or taken down. To move the stack, remove it from that environment first (Stacks → Delete, or mcharbor stack rm)",
		e.Name, e.EnvironmentName)
}

// WorkflowDeployer is how the workflow stack-deploy node deploys a stack: through the stacks
// module, so the deploy events, the stack's hooks and the loop guards apply to it. It never
// takes over a stack another owner manages.
type WorkflowDeployer interface {
	// DeployForWorkflow creates or updates the stack called name in envID from compose and runs
	// it up, returning the stack's name.
	DeployForWorkflow(ctx context.Context, envID, name, compose string) (string, error)
}

// WorkflowOwner is the owner a stack deployed from a workflow is recorded under.
const WorkflowOwner = "workflow"

// Deploy is one stack deploy as the events below report it. ErrorCode is set only on a failed
// or refused deploy and is the i18n code the operator sees, never the compose output.
type Deploy struct {
	DeployID      string
	StackID       string
	StackName     string
	EnvironmentID string
	Action        DeployAction
	Actor         string
	ComposeHash   string
	ErrorCode     string
}

// Payload is the message a workflow receives for this deploy, whether it is a stack-deploy-trigger
// firing or a stack's before or after hook: the one shape both read, so a workflow can serve either.
func (d Deploy) Payload(phase string) map[string]any {
	return map[string]any{
		"phase":         phase,
		"deployId":      d.DeployID,
		"stackId":       d.StackID,
		"stack":         d.StackName,
		"environmentId": d.EnvironmentID,
		"action":        string(d.Action),
		"actor":         d.Actor,
		"composeHash":   d.ComposeHash,
		"errorCode":     d.ErrorCode,
	}
}

// DeployStartedEvent is stacks.deploy_started: a deploy passed its before-hook and is about to
// run compose.
var DeployStartedEvent = hooks.NewEvent[Deploy]("stacks.deploy_started")

// DeployedEvent is stacks.deployed: compose finished successfully.
var DeployedEvent = hooks.NewEvent[Deploy]("stacks.deployed")

// DeployFailedEvent is stacks.deploy_failed: compose failed, or a before-hook refused the deploy.
var DeployFailedEvent = hooks.NewEvent[Deploy]("stacks.deploy_failed")

type automatedKey struct{}

// Origins of an automated deploy: a workflow run that a stack's hook started, or one that a
// deploy event triggered.
const (
	OriginHook  = "hook"
	OriginEvent = "event"
)

// WithAutomated marks ctx as belonging to a workflow run that a deploy hook or a deploy event
// started, so the stacks module can cap how often such runs deploy a stack (a loop between
// two stacks that trigger each other never passes through the same-stack check).
func WithAutomated(ctx context.Context, origin string) context.Context {
	return context.WithValue(ctx, automatedKey{}, origin)
}

// AutomatedOrigin returns the origin WithAutomated set, or "" for an interactive deploy.
func AutomatedOrigin(ctx context.Context) string {
	o, _ := ctx.Value(automatedKey{}).(string)
	return o
}

type hookRunKey struct{}

// WithHookRun marks ctx as belonging to a deploy hook's workflow run for stackID, so a deploy
// of that same stack started from inside the run is refused instead of recursing.
func WithHookRun(ctx context.Context, stackID string) context.Context {
	prev, _ := ctx.Value(hookRunKey{}).([]string)
	next := append(append([]string(nil), prev...), stackID)
	return context.WithValue(ctx, hookRunKey{}, next)
}

// InHookRun reports whether ctx descends from a deploy hook's run for stackID.
func InHookRun(ctx context.Context, stackID string) bool {
	ids, _ := ctx.Value(hookRunKey{}).([]string)
	for _, id := range ids {
		if id == stackID {
			return true
		}
	}
	return false
}
