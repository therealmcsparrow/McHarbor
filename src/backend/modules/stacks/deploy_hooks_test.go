// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

const hookCompose = "services:\n  web:\n    image: busybox\n"

// fakeRunner is the workflow Runner a stack's hooks run through in these tests.
type fakeRunner struct {
	mu       sync.Mutex
	names    map[string]string
	before   func(ctx context.Context, id string, input map[string]any, timeout time.Duration) (wfc.RunResult, error)
	started  []string
	startCtx []context.Context
	inputs   []map[string]any
	timeouts []time.Duration
}

func (f *fakeRunner) Describe(_ context.Context, id string) (string, error) {
	if name, ok := f.names[id]; ok {
		return name, nil
	}
	return "", wfc.ErrWorkflowNotFound
}

func (f *fakeRunner) RunAndWait(ctx context.Context, id string, input map[string]any, timeout time.Duration) (wfc.RunResult, error) {
	f.mu.Lock()
	f.timeouts = append(f.timeouts, timeout)
	f.inputs = append(f.inputs, input)
	f.mu.Unlock()
	if f.before != nil {
		return f.before(ctx, id, input, timeout)
	}
	return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: f.names[id], Status: wfc.StatusCompleted}, nil
}

func (f *fakeRunner) Start(ctx context.Context, id string, input map[string]any) (wfc.RunResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, id)
	f.startCtx = append(f.startCtx, ctx)
	f.inputs = append(f.inputs, input)
	return wfc.RunResult{RunID: "run-after", WorkflowID: id, WorkflowName: f.names[id], Status: wfc.StatusRunning}, nil
}

func (f *fakeRunner) outcome(status string) {
	f.before = func(_ context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: f.names[id], Status: status, Error: "node n1 failed"}, nil
	}
}

// deployEvent is one delivered deploy event with the phase it arrived as, kept together so a
// phase can never be paired with another event's payload.
type deployEvent struct {
	phase string
	d     stacksc.Deploy
}

type deployHarness struct {
	svc    *Service
	hub    *DeployHub
	runner *fakeRunner
	events chan deployEvent
	ran    []string
	failed bool
}

func newDeployHarness(t *testing.T) *deployHarness {
	t.Helper()
	svc, _ := sgService(t)
	h := &deployHarness{svc: svc, events: make(chan deployEvent, 64),
		runner: &fakeRunner{names: map[string]string{"wf-before": "Back up the database", "wf-after": "Tell the team"}}}
	// One worker delivers events in the order they were published. The bus fans events out over a
	// pool and promises no order across them, so with the default pool a slow runner can hand
	// "deployed" to a handler before "started"; these tests assert the publish order.
	bus := hooks.NewBus(hooks.WithWorkers(1))
	t.Cleanup(func() {
		if err := bus.Close(context.Background()); err != nil {
			t.Logf("closing the bus: %v", err)
		}
	})
	for phase, ev := range map[string]*hooks.Event[stacksc.Deploy]{
		"started": stacksc.DeployStartedEvent, "deployed": stacksc.DeployedEvent, "failed": stacksc.DeployFailedEvent,
	} {
		phase := phase
		if _, err := hooks.Subscribe(bus, ev, func(_ context.Context, d stacksc.Deploy) { h.events <- deployEvent{phase: phase, d: d} }); err != nil {
			t.Fatal(err)
		}
	}
	h.hub = NewDeployHub()
	h.hub.Attach(bus, h.runner, nil)
	svc.hub = h.hub
	svc.SetPermissionChecker(fakePerms{allowed: true})
	svc.composeRunner = func(cmd *exec.Cmd) error {
		h.ran = append(h.ran, strings.Join(cmd.Args, " "))
		if h.failed {
			return errors.New("compose failed")
		}
		return nil
	}
	return h
}

// next returns the next event and its phase, failing the test when none arrives.
func (h *deployHarness) next(t *testing.T) (string, stacksc.Deploy) {
	t.Helper()
	select {
	case e := <-h.events:
		return e.phase, e.d
	case <-time.After(2 * time.Second):
		t.Fatal("no deploy event arrived")
		return "", stacksc.Deploy{}
	}
}

func (h *deployHarness) quiet(t *testing.T) {
	t.Helper()
	select {
	case e := <-h.events:
		t.Fatalf("unexpected %s event", e.phase)
	case <-time.After(150 * time.Millisecond):
	}
}

func (h *deployHarness) stack(t *testing.T, name string) string {
	t.Helper()
	return createStackOn(t, h.svc, name, "envBBB", hookCompose)
}

// fakePerms answers every workflows.run check the same way.
type fakePerms struct{ allowed bool }

func (f fakePerms) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return f.allowed, nil
}

// asUser returns ctx as a signed-in user's request would carry it.
func asUser(ctx context.Context) context.Context {
	return context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: "u1", Username: "ada"})
}

func (h *deployHarness) setHooks(t *testing.T, name string, in DeployHooks) {
	t.Helper()
	if _, err := h.svc.SetDeployHooks(asUser(context.Background()), name, in); err != nil {
		t.Fatalf("SetDeployHooks: %v", err)
	}
}

// TestEveryDeployPathPublishesStartedThenDeployed: create, up, restart, update, reinstall, a
// git redeploy and a build's redeploy each publish started and deployed with their own action.
func TestEveryDeployPathPublishesStartedThenDeployed(t *testing.T) {
	h := newDeployHarness(t)
	ctx := context.Background()
	id := h.stack(t, "web")
	env := "envBBB"

	paths := []struct {
		name   string
		action stacksc.DeployAction
		run    func() error
	}{
		{"up", stacksc.ActionUp, func() error { return resultErr(h.svc.Up(ctx, "web")) }},
		{"restart", stacksc.ActionRestart, func() error { return resultErr(h.svc.Restart(ctx, "web")) }},
		{"update", stacksc.ActionUpdate, func() error { r, err := h.svc.UpdateManagedStack(ctx, "web"); return orErr(r, err) }},
		{"reinstall", stacksc.ActionReinstall, func() error { r, err := h.svc.ReinstallManagedStack(ctx, "web"); return orErr(r, err) }},
		{"webhook redeploy", stacksc.ActionWebhookRedeploy, func() error { return h.svc.RedeployForBuild(ctx, env, "web") }},
		{"create", stacksc.ActionCreate, func() error {
			_, err := h.svc.Create(ctx, CreateRequest{Name: "fresh", Compose: hookCompose, EnvironmentID: &env, AutoStart: true})
			return err
		}},
		{"git redeploy", stacksc.ActionGitRedeploy, func() error {
			_, err := h.svc.DeployOwnedStack(ctx, env, "gitstack", "gitops", hookCompose)
			return err
		}},
	}
	for _, p := range paths {
		if err := p.run(); err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		phase, d := h.next(t)
		if phase != "started" || d.Action != p.action {
			t.Fatalf("%s: first event = %s/%s, want started/%s", p.name, phase, d.Action, p.action)
		}
		phase, d = h.next(t)
		if phase != "deployed" || d.Action != p.action || d.StackName == "" || d.EnvironmentID != env || d.ComposeHash == "" || d.Actor != "system" {
			t.Fatalf("%s: second event = %s %+v", p.name, phase, d)
		}
	}
	if d := mustHistory(t, h.svc, "web"); len(d) != 5 || d[0].Status != deploySucceeded {
		t.Fatalf("history of web = %+v", d)
	}
	_ = id
}

func resultErr(r *ComposeResult) error {
	if r == nil || !r.Success {
		return errors.New("compose did not succeed")
	}
	return nil
}

func orErr(r *ComposeResult, err error) error {
	if err != nil {
		return err
	}
	return resultErr(r)
}

func mustHistory(t *testing.T, svc *Service, name string) []DeployRecord {
	t.Helper()
	recs, err := svc.DeployHistory(context.Background(), name, 25)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func TestFailedComposePublishesStartedThenFailed(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.failed = true
	if res := h.svc.Up(context.Background(), "web"); res.Success {
		t.Fatal("compose was meant to fail")
	}
	if phase, _ := h.next(t); phase != "started" {
		t.Fatalf("first event %s", phase)
	}
	phase, d := h.next(t)
	if phase != "failed" || d.ErrorCode != string(ErrStackDeployFailed) {
		t.Fatalf("second event = %s %+v", phase, d)
	}
	if recs := mustHistory(t, h.svc, "web"); recs[0].Status != deployFailed {
		t.Fatalf("history = %+v", recs[0])
	}
}

func TestBeforeHookRunsBeforeComposeAndReceivesTheDeploy(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	h.runner.before = func(_ context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		if len(h.ran) != 0 {
			t.Error("the hook ran after compose")
		}
		return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusCompleted}, nil
	}
	if res := h.svc.Up(context.Background(), "web"); !res.Success {
		t.Fatalf("Up: %+v", res)
	}
	if len(h.ran) == 0 {
		t.Fatal("compose never ran")
	}
	in := h.runner.inputs[0]
	if in["stack"] != "web" || in["environmentId"] != "envBBB" || in["action"] != "up" || in["composeHash"] == "" || in["actor"] != "system" {
		t.Fatalf("hook input = %+v", in)
	}
	if h.runner.timeouts[0] != 5*time.Minute {
		t.Fatalf("default timeout = %s, want 5m", h.runner.timeouts[0])
	}
	rec := mustHistory(t, h.svc, "web")[0]
	if rec.BeforeRunID != "run-before" || rec.BeforeOutcome != "ok" || rec.HookWarning || rec.Status != deploySucceeded {
		t.Fatalf("record = %+v", rec)
	}
}

func TestFailedBeforeHookRefusesTheDeploy(t *testing.T) {
	for _, status := range []string{wfc.StatusFailed, wfc.StatusTimedOut} {
		t.Run(status, func(t *testing.T) {
			h := newDeployHarness(t)
			h.stack(t, "web")
			h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
			h.runner.outcome(status)
			logger := audit.NewLogger(h.svc.db, "test-secret")
			h.hub.SetAuditor(logger)

			res := h.svc.Up(context.Background(), "web")
			if res.Success || res.HookRefusal == nil {
				t.Fatalf("the deploy must be refused: %+v", res)
			}
			ref := res.HookRefusal
			if ref.Code != ErrStackDeployRefusedByHook || ref.WorkflowName != "Back up the database" || ref.RunID != "run-before" {
				t.Fatalf("refusal = %+v", ref)
			}
			if !strings.Contains(ref.Error(), "Back up the database") || !strings.Contains(ref.Error(), "run-before") {
				t.Fatalf("the error must name the workflow and the run: %q", ref.Error())
			}
			if len(h.ran) != 0 {
				t.Fatalf("compose ran despite the refusal: %v", h.ran)
			}
			phase, d := h.next(t)
			if phase != "failed" || d.ErrorCode != string(ErrStackDeployRefusedByHook) {
				t.Fatalf("event = %s %+v", phase, d)
			}
			h.quiet(t)
			rec := mustHistory(t, h.svc, "web")[0]
			if rec.Status != deployRefused || rec.BeforeRunID != "run-before" || rec.ErrorCode != string(ErrStackDeployRefusedByHook) {
				t.Fatalf("record = %+v", rec)
			}
			wantOutcome := "failed"
			if status == wfc.StatusTimedOut {
				wantOutcome = "timeout"
			}
			if rec.BeforeOutcome != wantOutcome {
				t.Fatalf("outcome = %s, want %s", rec.BeforeOutcome, wantOutcome)
			}
			var n int
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) && n == 0 {
				if err := h.svc.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE action = 'stack.deploy_refused_by_hook' AND entity_name = 'web'").Scan(&n); err != nil {
					t.Fatal(err)
				}
				time.Sleep(20 * time.Millisecond)
			}
			if n != 1 {
				t.Fatalf("stack.deploy_refused_by_hook audit rows = %d, want 1", n)
			}
		})
	}
}

func TestBeforeHookErrorRefusesInRefuseModeAndWarnsInWarnMode(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	h.runner.before = func(context.Context, string, map[string]any, time.Duration) (wfc.RunResult, error) {
		return wfc.RunResult{}, wfc.ErrWorkflowNotFound
	}
	if res := h.svc.Up(context.Background(), "web"); res.HookRefusal == nil || res.HookRefusal.Outcome != "error" {
		t.Fatalf("a hook that cannot run must refuse in refuse mode: %+v", res)
	}
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before", BeforeOnFailure: OnFailureWarn})
	if res := h.svc.Up(context.Background(), "web"); !res.Success {
		t.Fatalf("warn mode must continue: %+v", res)
	}
}

func TestWarnModeContinuesAndRecordsTheWarning(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before", BeforeOnFailure: OnFailureWarn})
	h.runner.outcome(wfc.StatusFailed)

	res := h.svc.Up(context.Background(), "web")
	if !res.Success || res.HookRefusal != nil {
		t.Fatalf("warn mode must not refuse: %+v", res)
	}
	if len(h.ran) == 0 {
		t.Fatal("warn mode did not deploy")
	}
	rec := mustHistory(t, h.svc, "web")[0]
	if rec.Status != deploySucceeded || !rec.HookWarning || rec.BeforeRunID != "run-before" || rec.BeforeOutcome != "failed" {
		t.Fatalf("record = %+v", rec)
	}
}

func TestBeforeHookTimeoutIsTheConfiguredOne(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before", BeforeTimeoutSeconds: 90})
	h.svc.Up(context.Background(), "web")
	if h.runner.timeouts[0] != 90*time.Second {
		t.Fatalf("timeout = %s, want 90s", h.runner.timeouts[0])
	}
}

func TestHookSettingsAreValidatedServerSide(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	ctx := asUser(context.Background())
	bad := map[string]DeployHooks{
		"timeout over 60 minutes": {BeforeWorkflowID: "wf-before", BeforeTimeoutSeconds: 3601},
		"negative timeout":        {BeforeWorkflowID: "wf-before", BeforeTimeoutSeconds: -5},
		"unknown failure mode":    {BeforeWorkflowID: "wf-before", BeforeOnFailure: "ignore"},
		"unknown after condition": {AfterWorkflowID: "wf-after", AfterWhen: "sometimes"},
		"unknown workflow":        {BeforeWorkflowID: "wf-nope"},
		"unknown after workflow":  {AfterWorkflowID: "wf-nope"},
	}
	for name, in := range bad {
		if _, err := h.svc.SetDeployHooks(ctx, "web", in); !errors.Is(err, ErrHooksInvalid) {
			t.Errorf("%s: err = %v, want ErrHooksInvalid", name, err)
		}
	}
	view, err := h.svc.SetDeployHooks(ctx, "web", DeployHooks{BeforeWorkflowID: "wf-before", BeforeTimeoutSeconds: MaxBeforeTimeoutSeconds})
	if err != nil || view.BeforeTimeoutSeconds != 3600 || view.BeforeWorkflowName != "Back up the database" || view.BeforeOnFailure != OnFailureRefuse || view.AfterWhen != AfterSuccess {
		t.Fatalf("the maximum and the defaults must be accepted: %+v, %v", view, err)
	}
	cleared, err := h.svc.SetDeployHooks(ctx, "web", DeployHooks{})
	if err != nil || cleared.BeforeWorkflowID != "" || cleared.BeforeTimeoutSeconds != DefaultBeforeTimeoutSeconds {
		t.Fatalf("clearing = %+v, %v", cleared, err)
	}
	if missing, err := h.svc.SetDeployHooks(ctx, "ghost", DeployHooks{}); missing != nil || err != nil {
		t.Fatalf("an unknown stack is nil, nil, got %+v, %v", missing, err)
	}
}

func TestAfterHookStartsOnTheConfiguredOutcomeAndRecordsTheRun(t *testing.T) {
	cases := []struct {
		when    string
		failed  bool
		wantRun bool
	}{
		{AfterSuccess, false, true}, {AfterSuccess, true, false},
		{AfterFailure, false, false}, {AfterFailure, true, true},
		{AfterAlways, false, true}, {AfterAlways, true, true},
	}
	for _, c := range cases {
		h := newDeployHarness(t)
		h.stack(t, "web")
		h.setHooks(t, "web", DeployHooks{AfterWorkflowID: "wf-after", AfterWhen: c.when})
		h.failed = c.failed
		h.svc.Up(context.Background(), "web")
		if got := len(h.runner.started) == 1; got != c.wantRun {
			t.Errorf("when=%s failed=%v: started=%v, want %v", c.when, c.failed, h.runner.started, c.wantRun)
			continue
		}
		rec := mustHistory(t, h.svc, "web")[0]
		if c.wantRun && (rec.AfterRunID != "run-after" || rec.AfterWorkflowName != "Tell the team") {
			t.Errorf("when=%s failed=%v: record = %+v", c.when, c.failed, rec)
		}
		if !c.wantRun && rec.AfterRunID != "" {
			t.Errorf("when=%s failed=%v: an after run was recorded: %+v", c.when, c.failed, rec)
		}
		if c.wantRun && h.runner.inputs[0]["hook"] != "after" {
			t.Errorf("the after hook must be told it is the after hook: %+v", h.runner.inputs[0])
		}
	}
}

// TestDeployFromInsideItsOwnHookIsRefused: a hook workflow that deploys the stack it belongs to
// would loop; the nested deploy is refused with its own code and compose never runs for it.
func TestDeployFromInsideItsOwnHookIsRefused(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	var nested *ComposeResult
	entries := 0
	h.runner.before = func(ctx context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		if entries++; entries > 2 {
			// A guard that is gone recurses for ever; stop it so the test fails instead of hanging.
			return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusCompleted}, nil
		}
		nested = h.svc.Up(ctx, "web")
		return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusCompleted}, nil
	}
	if res := h.svc.Up(context.Background(), "web"); !res.Success {
		t.Fatalf("the outer deploy must still go ahead: %+v", res)
	}
	if nested == nil || nested.Success || nested.HookRefusal == nil || nested.HookRefusal.Code != ErrStackDeployHookRecursion {
		t.Fatalf("nested deploy = %+v", nested)
	}
	if len(h.ran) != 1 {
		t.Fatalf("compose ran %d times, want only the outer deploy: %v", len(h.ran), h.ran)
	}
	recs := mustHistory(t, h.svc, "web")
	if len(recs) != 2 || recs[0].Status != deploySucceeded && recs[1].Status != deploySucceeded {
		t.Fatalf("history = %+v", recs)
	}
	refused := 0
	for _, r := range recs {
		if r.Status == deployRefused && r.ErrorCode == string(ErrStackDeployHookRecursion) {
			refused++
		}
	}
	if refused != 1 {
		t.Fatalf("want one refused-by-recursion record: %+v", recs)
	}
}

// TestSecondDeployWhileTheHookRunsIsRefusedAsInProgress covers a deploy that reaches the stack
// while another waits on its hook, with no context mark to tell it from a stranger's: it is
// refused with its own code, not the recursion one.
func TestSecondDeployWhileTheHookRunsIsRefusedAsInProgress(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	var nested *ComposeResult
	entries := 0
	h.runner.before = func(_ context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		if entries++; entries > 2 {
			return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusCompleted}, nil
		}
		nested = h.svc.Up(context.Background(), "web") //nolint:contextcheck // simulates a path that dropped the hook's context
		return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusCompleted}, nil
	}
	h.svc.Up(context.Background(), "web")
	if nested == nil || nested.HookRefusal == nil || nested.HookRefusal.Code != ErrStackDeployInProgress {
		t.Fatalf("nested deploy = %+v", nested)
	}
}

// TestAfterHookCannotRedeployItsOwnStack: no busy flag is held while an after-hook runs, so only
// the context mark stops it from deploying the stack it was started by.
func TestAfterHookCannotRedeployItsOwnStack(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{AfterWorkflowID: "wf-after"})
	var nested *ComposeResult
	inner := &afterRunner{fakeRunner: h.runner}
	starts := 0
	inner.onStart = func(ctx context.Context) {
		starts++
		if starts > 2 {
			return // a guard that is gone would recurse for ever; stop it so the test fails instead of hanging
		}
		nested = h.svc.Up(ctx, "web")
	}
	h.hub.SetRunner(inner)
	h.svc.Up(context.Background(), "web")
	if nested == nil || nested.Success || nested.HookRefusal == nil || nested.HookRefusal.Code != ErrStackDeployHookRecursion {
		t.Fatalf("nested deploy = %+v", nested)
	}
	if starts != 1 {
		t.Fatalf("the after hook started %d times, want 1", starts)
	}
	if len(h.ran) != 1 {
		t.Fatalf("compose ran %d times, want 1: %v", len(h.ran), h.ran)
	}
}

type afterRunner struct {
	*fakeRunner
	onStart func(ctx context.Context)
}

func (a *afterRunner) Start(ctx context.Context, id string, input map[string]any) (wfc.RunResult, error) {
	a.onStart(ctx)
	return a.fakeRunner.Start(ctx, id, input)
}

func TestAfterHookRunsMarkedAsAHookRun(t *testing.T) {
	h := newDeployHarness(t)
	id := h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{AfterWorkflowID: "wf-after"})
	h.svc.Up(context.Background(), "web")
	if len(h.runner.startCtx) != 1 || !stacksc.InHookRun(h.runner.startCtx[0], id) {
		t.Fatal("the after hook must run in a hook context, so it cannot redeploy its own stack")
	}
}

func TestWithoutAWorkflowRunnerHooksAreUnavailableAndDeploysRunNormally(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before", AfterWorkflowID: "wf-after"})
	h.hub.SetRunner(nil)

	view, err := h.svc.DeployHooks(context.Background(), "web")
	if err != nil || view.Available {
		t.Fatalf("hooks must read as unavailable: %+v, %v", view, err)
	}
	if res := h.svc.Up(context.Background(), "web"); !res.Success || res.HookRefusal != nil {
		t.Fatalf("the deploy must run normally: %+v", res)
	}
	if _, err := h.svc.SetDeployHooks(context.Background(), "web", DeployHooks{BeforeWorkflowID: "wf-before"}); !errors.Is(err, ErrHooksUnavailable) {
		t.Fatalf("setting a hook without a runner: %v", err)
	}
	if _, err := h.svc.SetDeployHooks(context.Background(), "web", DeployHooks{}); err != nil {
		t.Fatalf("clearing hooks needs no runner: %v", err)
	}
}

func TestHookRefusalIsAnsweredWithTheWorkflowAndTheRun(t *testing.T) {
	ref := &HookRefusal{Code: ErrStackDeployRefusedByHook, Outcome: "failed", WorkflowID: "wf-before", WorkflowName: "Back up the database", RunID: "run-9"}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stacks/web/up", nil)
	if !writeHookRefusalError(rec, req, errors.Join(errors.New("wrapped"), ref)) {
		t.Fatal("a wrapped HookRefusal must be recognised")
	}
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || !strings.Contains(body, string(ErrStackDeployRefusedByHook)) ||
		!strings.Contains(body, `"runId":"run-9"`) || !strings.Contains(body, `"workflowName":"Back up the database"`) {
		t.Fatalf("response = %d %s", rec.Code, body)
	}
}
