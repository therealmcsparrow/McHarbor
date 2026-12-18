// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rs/xid"

	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
)

// hookRunTrigger is the trigger label a run started through the Runner contract carries.
const hookRunTrigger = "hook"

// hookBackgroundTimeout caps a fire-and-forget run, which has no caller waiting on it.
const hookBackgroundTimeout = 10 * time.Minute

// hookRunner is the workflows module's side of core/contracts/workflows: it runs one workflow
// for another module and records the run before it starts, so its id can be linked at once.
type hookRunner struct {
	ts *TriggerService
	// exec runs the workflow graph; tests replace it, production uses the service's executor.
	exec func(ctx context.Context, wf *Workflow, opts workflowRunOptions, emit workflowEmitter) workflowRunResult
}

// NewHookRunner returns ts as the workflow Runner other modules reach through the contract.
func NewHookRunner(ts *TriggerService) wfc.Runner { return &hookRunner{ts: ts} }

func (h *hookRunner) execute(ctx context.Context, wf *Workflow, opts workflowRunOptions) workflowRunResult {
	if h.exec != nil {
		return h.exec(ctx, wf, opts, nil)
	}
	return h.ts.service.ExecuteWorkflow(ctx, wf, opts, nil)
}

// Describe returns the workflow's name.
func (h *hookRunner) Describe(ctx context.Context, workflowID string) (string, error) {
	wf, err := h.ts.service.Get(ctx, workflowID)
	if err != nil {
		return "", err
	}
	if wf == nil {
		return "", wfc.ErrWorkflowNotFound
	}
	return wf.Name, nil
}

// hookStartNode picks where a hook run enters the canvas: its stack-deploy-trigger node, so the
// workflow that listens for deploys can also be the hook. A canvas without one is entered
// through its link-in nodes.
func hookStartNode(canvasData string) (nodeID string, linkIns bool) {
	var canvas CanvasData
	if err := json.Unmarshal([]byte(canvasData), &canvas); err != nil {
		return "", false
	}
	for _, n := range canvas.Nodes {
		if n.Action == NodeStackDeploy && !n.Disabled {
			return n.ID, false
		}
	}
	return "", true
}

func (h *hookRunner) options(wf *Workflow, input map[string]any, timeout time.Duration) workflowRunOptions {
	start, linkIns := hookStartNode(wf.CanvasData)
	msg := NewMsg(input)
	msg["topic"] = NodeStackDeploy
	env, _ := input["environmentId"].(string)
	return workflowRunOptions{
		Timeout: timeout, WorkflowID: wf.ID, Trigger: hookRunTrigger, StartNodeID: start,
		StartMsg: msg, StartInputMsg: msg, FallbackEnvID: env, AutoEnqueueLinkIns: linkIns,
	}
}

func (h *hookRunner) begin(ctx context.Context, workflowID string) (*Workflow, string, error) {
	wf, err := h.ts.service.Get(ctx, workflowID)
	if err != nil {
		return nil, "", err
	}
	if wf == nil {
		return nil, "", wfc.ErrWorkflowNotFound
	}
	runID := xid.New().String()
	if err := h.ts.service.insertRunning(ctx, runID, workflowID, hookRunTrigger); err != nil {
		return nil, "", err
	}
	return wf, runID, nil
}

func resultOf(wf *Workflow, runID string, res workflowRunResult, timedOut bool) wfc.RunResult {
	out := wfc.RunResult{RunID: runID, WorkflowID: wf.ID, WorkflowName: wf.Name, Status: wfc.StatusCompleted, Error: res.Error, DurationMs: res.DurationMs}
	switch {
	case timedOut:
		out.Status = wfc.StatusTimedOut
	case res.Status != "completed":
		out.Status = wfc.StatusFailed
	}
	return out
}

// RunAndWait runs the workflow and returns when it ends or timeout passes, whichever is first.
func (h *hookRunner) RunAndWait(ctx context.Context, workflowID string, input map[string]any, timeout time.Duration) (wfc.RunResult, error) {
	wf, runID, err := h.begin(ctx, workflowID)
	if err != nil {
		return wfc.RunResult{}, err
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan workflowRunResult, 1)
	// goroutine lifecycle: it ends when the run returns, and cancel() above ends a run that outlives timeout.
	go func() { done <- h.execute(runCtx, wf, h.options(wf, input, timeout)) }()

	started := time.Now()
	var res workflowRunResult
	timedOut := false
	select {
	case res = <-done:
		timedOut = res.Status == "cancelled" && runCtx.Err() == context.DeadlineExceeded
	case <-runCtx.Done():
		timedOut = runCtx.Err() == context.DeadlineExceeded
		res = workflowRunResult{Status: "failed", Error: runCtx.Err().Error(), DurationMs: time.Since(started).Milliseconds()}
	}
	out := resultOf(wf, runID, res, timedOut)
	h.ts.service.finishRun(context.WithoutCancel(ctx), runID, recordedStatus(out.Status), res.DurationMs, res.NodesExecuted, res.Error)
	return out, nil
}

// Start runs the workflow in the background and returns its run id at once.
func (h *hookRunner) Start(ctx context.Context, workflowID string, input map[string]any) (wfc.RunResult, error) {
	wf, runID, err := h.begin(ctx, workflowID)
	if err != nil {
		return wfc.RunResult{}, err
	}
	bg := context.WithoutCancel(ctx)
	// goroutine lifecycle: the run is bounded by hookBackgroundTimeout inside ExecuteWorkflow.
	go func() {
		res := h.execute(bg, wf, h.options(wf, input, hookBackgroundTimeout))
		out := resultOf(wf, runID, res, res.Status == "cancelled")
		h.ts.service.finishRun(bg, runID, recordedStatus(out.Status), res.DurationMs, res.NodesExecuted, res.Error)
	}()
	return wfc.RunResult{RunID: runID, WorkflowID: wf.ID, WorkflowName: wf.Name, Status: wfc.StatusRunning}, nil
}

// recordedStatus maps a contract status to one the run history already knows; a timeout is a
// cancelled run there.
func recordedStatus(status string) string {
	if status == wfc.StatusTimedOut {
		return "cancelled"
	}
	return status
}

// insertRunning records a run that has begun, so a link to it works while it is still going.
func (s *Service) insertRunning(ctx context.Context, runID, workflowID, trigger string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO workflow_runs (id, workflow_id, status, trigger, duration_ms, node_count, error, started_at, finished_at) VALUES (?, ?, 'running', ?, 0, 0, '', ?, '')",
		runID, workflowID, trigger, now,
	); err != nil {
		return fmt.Errorf("recording the workflow run: %w", err)
	}
	return nil
}

// finishRun closes a run insertRunning opened.
func (s *Service) finishRun(ctx context.Context, runID, status string, durationMs int64, nodes int, errMsg string) {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		"UPDATE workflow_runs SET status = ?, duration_ms = ?, node_count = ?, error = ?, finished_at = ? WHERE id = ?",
		status, durationMs, nodes, errMsg, now, runID,
	); err != nil {
		s.logger.Error("workflows: finishing the run record failed", "error", err, "run", runID)
	}
}
