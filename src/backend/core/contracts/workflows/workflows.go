// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package workflows is the contract other modules run a workflow through: a stack's deploy
// hooks wait for one workflow or start another, and none imports the workflows module.
//
// Layer: platform.
package workflows

import (
	"context"
	"errors"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Run outcomes a Runner reports.
const (
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	// StatusTimedOut is a run that did not finish inside the caller's timeout.
	StatusTimedOut = "timeout"
)

// ErrWorkflowNotFound is returned when the workflow id names no workflow.
var ErrWorkflowNotFound = errors.New("workflows: workflow not found")

// RunResult is how one run ended. RunID names the workflow_runs record, which exists from the
// moment the run starts so a link to it works while the run is still going.
type RunResult struct {
	RunID        string
	WorkflowID   string
	WorkflowName string
	Status       string
	Error        string
	DurationMs   int64
}

// Runner runs workflows for another module. The run acts as the system; the caller names the
// person it acts for inside input.
type Runner interface {
	// RunAndWait runs the workflow with input as its start message and waits up to timeout for
	// it to end. A run that outlives timeout is cancelled and reported as StatusTimedOut.
	RunAndWait(ctx context.Context, workflowID string, input map[string]any, timeout time.Duration) (RunResult, error)
	// Start runs the workflow in the background and returns its run id at once.
	Start(ctx context.Context, workflowID string, input map[string]any) (RunResult, error)
	// Describe returns the workflow's name, or ErrWorkflowNotFound.
	Describe(ctx context.Context, workflowID string) (string, error)
}

// Key names the workflow runner in a module plan; the workflows module provides it.
var Key = module.NewKey[Runner]("workflows.runner")
