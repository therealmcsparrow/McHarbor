// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"errors"
	"testing"
	"time"

	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
)

type runnerHarness struct {
	runner *hookRunner
	opts   chan workflowRunOptions
	svc    *Service
}

func newRunnerHarness(t *testing.T, exec func(ctx context.Context, opts workflowRunOptions) workflowRunResult) *runnerHarness {
	t.Helper()
	database := fwdDB(t)
	svc := &Service{db: database, logger: quietFwdLogger()}
	canvas := `{"nodes":[{"id":"n1","action":"delay","config":{}},{"id":"trig","action":"` + NodeStackDeploy + `","config":{}}],"edges":[]}`
	if _, err := database.Exec(`INSERT INTO workflows (id, name, status, canvas_data, created_at, updated_at)
		VALUES ('hook1', 'Back up the database', 'draft', ?, '2026-09-30T00:00:00Z', '2026-09-30T00:00:00Z')`, canvas); err != nil {
		t.Fatal(err)
	}
	h := &runnerHarness{svc: svc, opts: make(chan workflowRunOptions, 4)}
	h.runner = &hookRunner{ts: &TriggerService{service: svc, logger: quietFwdLogger()},
		exec: func(ctx context.Context, _ *Workflow, opts workflowRunOptions, _ workflowEmitter) workflowRunResult {
			h.opts <- opts
			return exec(ctx, opts)
		}}
	return h
}

func (h *runnerHarness) runRow(t *testing.T, runID string) (status, trigger string) {
	t.Helper()
	if err := h.svc.db.QueryRow("SELECT status, trigger FROM workflow_runs WHERE id = ?", runID).Scan(&status, &trigger); err != nil {
		t.Fatalf("run %s not recorded: %v", runID, err)
	}
	return status, trigger
}

func TestRunAndWaitReportsCompletionAndRecordsTheRun(t *testing.T) {
	h := newRunnerHarness(t, func(context.Context, workflowRunOptions) workflowRunResult {
		return workflowRunResult{Status: "completed", DurationMs: 5, NodesExecuted: 2}
	})
	res, err := h.runner.RunAndWait(context.Background(), "hook1", map[string]any{"stack": "web", "environmentId": "e1"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != wfc.StatusCompleted || res.RunID == "" || res.WorkflowName != "Back up the database" {
		t.Fatalf("unexpected result %+v", res)
	}
	if status, trigger := h.runRow(t, res.RunID); status != "completed" || trigger != "hook" {
		t.Fatalf("run row = %s/%s", status, trigger)
	}
	opts := <-h.opts
	if opts.StartNodeID != "trig" || opts.FallbackEnvID != "e1" {
		t.Fatalf("the run must start at the deploy trigger node in the stack's environment: %+v", opts)
	}
	if payload, _ := opts.StartMsg["payload"].(map[string]any); payload["stack"] != "web" {
		t.Fatalf("the input must reach the start message: %+v", opts.StartMsg)
	}
}

func TestRunAndWaitReportsAFailedRun(t *testing.T) {
	h := newRunnerHarness(t, func(context.Context, workflowRunOptions) workflowRunResult {
		return workflowRunResult{Status: "failed", Error: "node n1 failed"}
	})
	res, err := h.runner.RunAndWait(context.Background(), "hook1", nil, time.Second)
	if err != nil || res.Status != wfc.StatusFailed || res.Error != "node n1 failed" {
		t.Fatalf("got %+v, %v", res, err)
	}
	if status, _ := h.runRow(t, res.RunID); status != "failed" {
		t.Fatalf("run row status = %s", status)
	}
}

func TestRunAndWaitTimesOutAndCancelsTheRun(t *testing.T) {
	cancelled := make(chan struct{})
	h := newRunnerHarness(t, func(ctx context.Context, _ workflowRunOptions) workflowRunResult {
		<-ctx.Done()
		close(cancelled)
		return workflowRunResult{Status: "cancelled", Error: ctx.Err().Error()}
	})
	started := time.Now()
	res, err := h.runner.RunAndWait(context.Background(), "hook1", nil, 50*time.Millisecond)
	if err != nil || res.Status != wfc.StatusTimedOut {
		t.Fatalf("got %+v, %v", res, err)
	}
	if time.Since(started) > 2*time.Second {
		t.Fatal("RunAndWait did not return at its timeout")
	}
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("the run was not cancelled when it timed out")
	}
	if status, _ := h.runRow(t, res.RunID); status != "cancelled" {
		t.Fatalf("a timed-out run is recorded as cancelled, got %s", status)
	}
}

func TestRunnerRefusesAnUnknownWorkflow(t *testing.T) {
	h := newRunnerHarness(t, func(context.Context, workflowRunOptions) workflowRunResult {
		return workflowRunResult{Status: "completed"}
	})
	if _, err := h.runner.RunAndWait(context.Background(), "missing", nil, time.Second); !errors.Is(err, wfc.ErrWorkflowNotFound) {
		t.Fatalf("RunAndWait: %v", err)
	}
	if _, err := h.runner.Start(context.Background(), "missing", nil); !errors.Is(err, wfc.ErrWorkflowNotFound) {
		t.Fatalf("Start: %v", err)
	}
	if _, err := h.runner.Describe(context.Background(), "missing"); !errors.Is(err, wfc.ErrWorkflowNotFound) {
		t.Fatalf("Describe: %v", err)
	}
}

func TestStartReturnsTheRunIdBeforeTheRunEnds(t *testing.T) {
	release := make(chan struct{})
	h := newRunnerHarness(t, func(context.Context, workflowRunOptions) workflowRunResult {
		<-release
		return workflowRunResult{Status: "completed"}
	})
	res, err := h.runner.Start(context.Background(), "hook1", map[string]any{"stack": "web"})
	if err != nil || res.RunID == "" || res.Status != wfc.StatusRunning {
		t.Fatalf("got %+v, %v", res, err)
	}
	if status, _ := h.runRow(t, res.RunID); status != "running" {
		t.Fatalf("the run must be linkable while it runs, status = %s", status)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if status, _ := h.runRow(t, res.RunID); status == "completed" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the background run was never closed")
}

func TestHookStartNodeFallsBackToLinkIns(t *testing.T) {
	if id, linkIns := hookStartNode(`{"nodes":[{"id":"a","action":"link-in"}]}`); id != "" || !linkIns {
		t.Fatalf("got %q, %v", id, linkIns)
	}
	if id, linkIns := hookStartNode(`{"nodes":[{"id":"a","action":"` + NodeStackDeploy + `","disabled":true}]}`); id != "" || !linkIns {
		t.Fatalf("a disabled trigger must not be the entry, got %q, %v", id, linkIns)
	}
}
