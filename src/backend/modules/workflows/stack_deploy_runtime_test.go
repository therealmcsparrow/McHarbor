// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

type fakeDeployer struct {
	ctx     context.Context
	env     string
	name    string
	compose string
	err     error
}

func (f *fakeDeployer) DeployForWorkflow(ctx context.Context, envID, name, compose string) (string, error) {
	f.ctx, f.env, f.name, f.compose = ctx, envID, name, compose
	return name, f.err
}

func deployNode() *CanvasNode {
	return &CanvasNode{ID: "n", Action: "stack-manage", Config: map[string]interface{}{
		"action": "deploy", "stack_name": "web", "compose_content": "services:\n  web:\n    image: busybox\n",
	}}
}

// TestStackDeployNodeDeploysThroughTheStacksContract: the node hands the compose file to the
// stacks module, with the run's context, instead of running docker compose itself, so the stack's
// events, hooks and loop guards apply to a workflow's deploy.
func TestStackDeployNodeDeploysThroughTheStacksContract(t *testing.T) {
	fake := &fakeDeployer{}
	s := &Service{logger: quietFwdLogger(), stackDeployer: fake}
	ctx := stacksc.WithHookRun(context.Background(), "stack-1")

	port, out, err := s.executeStackManage(ctx, deployNode(), NewMsg(nil), "env1")
	if err != nil || port != "output" {
		t.Fatalf("port %q, err %v, out %v", port, err, out)
	}
	if fake.name != "web" || fake.env != "env1" || fake.compose == "" {
		t.Fatalf("deployer got %+v", fake)
	}
	if !stacksc.InHookRun(fake.ctx, "stack-1") {
		t.Fatal("the node must pass the run's context on, or a hook workflow could deploy its own stack")
	}
	if payload, _ := out["payload"].(map[string]interface{}); payload["status"] != "deployed" {
		t.Fatalf("payload = %v", out["payload"])
	}
}

func TestStackDeployNodeReportsARefusedDeploy(t *testing.T) {
	s := &Service{logger: quietFwdLogger(), stackDeployer: &fakeDeployer{err: errors.New("deploy refused: the before-deploy hook failed")}}
	port, out, err := s.executeStackManage(context.Background(), deployNode(), NewMsg(nil), "env1")
	if err != nil || port != "error" {
		t.Fatalf("port %q, err %v", port, err)
	}
	if payload, _ := out["payload"].(map[string]interface{}); payload["output"] != "deploy refused: the before-deploy hook failed" {
		t.Fatalf("the refusal must reach the workflow: %v", out["payload"])
	}
}

// codedRefusal is a deploy refusal that names its i18n code, as the stacks module's hook refusals do.
type codedRefusal struct {
	code string
	args []any
}

func (c codedRefusal) Error() string   { return "deploy refused (english fallback)" }
func (c codedRefusal) MsgCode() string { return c.code }
func (c codedRefusal) MsgArgs() []any  { return c.args }

// TestStackDeployNodeRendersACodedRefusalInTheRunsLanguage: a refusal that carries an i18n code
// reaches the payload as that code plus the message in the run's language, not its English fallback.
func TestStackDeployNodeRendersACodedRefusalInTheRunsLanguage(t *testing.T) {
	refusal := codedRefusal{code: "err.stack.deploy_refused_by_hook", args: []any{"pre-flight"}}
	s := &Service{logger: quietFwdLogger(), stackDeployer: &fakeDeployer{err: fmt.Errorf("deploying: %w", refusal)}}
	ctx := i18n.WithLang(context.Background(), i18n.NL)
	_, out, err := s.executeStackManage(ctx, deployNode(), NewMsg(nil), "env1")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := out["payload"].(map[string]interface{})
	got, _ := payload["output"].(string)
	if payload["code"] != refusal.code || !strings.Contains(got, "pre-flight") || got == refusal.Error() || got != i18n.Tf(i18n.NL, i18n.MsgCode(refusal.code), "pre-flight") {
		t.Fatalf("payload = %v, want the code and the Dutch message naming the workflow", payload)
	}
}

func TestStackDeployNodeWithoutADeployerIsAnError(t *testing.T) {
	s := &Service{logger: quietFwdLogger()}
	if port, _, err := s.executeStackManage(context.Background(), deployNode(), NewMsg(nil), "env1"); err != nil || port != "error" {
		t.Fatalf("port %q, err %v", port, err)
	}
}

// TestDeployEventRunsAreMarkedAutomated: the run a deploy event starts carries the mark the stacks
// module counts against its loop cap.
func TestDeployEventRunsAreMarkedAutomated(t *testing.T) {
	leader, _ := fwdCluster(t, quietFwdLogger())
	canvas := `{"nodes":[{"id":"t","action":"` + NodeStackDeploy + `","config":{}}],"edges":[]}`
	if _, err := sharedDB(leader).Exec(`INSERT INTO workflows (id, name, status, canvas_data, created_at, updated_at)
		VALUES ('wf-ev', 'ev', 'active', ?, '2026-09-30T00:00:00Z', '2026-09-30T00:00:00Z')`, canvas); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	leader.ts.startRun = func(ctx context.Context, _, _, _ string, _ Msg) { got <- stacksc.AutomatedOrigin(ctx) }
	bus := hooks.NewBus()
	t.Cleanup(func() {
		if err := bus.Close(context.Background()); err != nil {
			t.Logf("closing the bus: %v", err)
		}
	})
	if err := SubscribeStackDeploy(bus, leader.ts, quietFwdLogger()); err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, stacksc.DeployedEvent, stacksc.Deploy{StackID: "s1", StackName: "web"})
	select {
	case origin := <-got:
		if origin != stacksc.OriginEvent {
			t.Fatalf("origin = %q", origin)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the event started no run")
	}
}

// TestRunAndWaitCancelledByItsCallerIsFailedNotTimedOut: only the hook's own timeout is a timeout.
func TestRunAndWaitCancelledByItsCallerIsFailedNotTimedOut(t *testing.T) {
	h := newRunnerHarness(t, func(ctx context.Context, _ workflowRunOptions) workflowRunResult {
		<-ctx.Done()
		return workflowRunResult{Status: "cancelled", Error: ctx.Err().Error()}
	})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	res, err := h.runner.RunAndWait(ctx, "hook1", nil, time.Minute)
	if err != nil || res.Status != wfc.StatusFailed {
		t.Fatalf("got %+v, %v; a cancelled caller is a failure, not a timeout", res, err)
	}
}
