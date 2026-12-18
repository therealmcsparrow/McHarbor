// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func (h *deployHarness) handler() http.Handler {
	hd := &Handler{
		app:     &router.AppDeps{Logger: slog.New(slog.DiscardHandler), AuditLog: audit.NewLogger(h.svc.db, "test-secret")},
		service: h.svc,
	}
	r := chi.NewRouter()
	r.Post("/stacks/{name}/up", hd.deployAsync(stacksc.ActionUp, "up", hd.HandleUp))
	return r
}

func (h *deployHarness) post(ctx context.Context, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, nil).WithContext(asUser(ctx))
	h.handler().ServeHTTP(rec, req)
	return rec
}

// waitDeploy polls the stack's newest deploy until it has the wanted status.
func waitDeploy(t *testing.T, svc *Service, name, want string) DeployRecord {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if recs := mustHistory(t, svc, name); len(recs) > 0 && recs[0].Status == want {
			return recs[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the newest deploy of %s never reached %s: %+v", name, want, mustHistory(t, svc, name))
	return DeployRecord{}
}

type envelope struct {
	Success bool   `json:"success"`
	Code    string `json:"code"`
	Error   string `json:"error"`
	Data    struct {
		Async    bool   `json:"async"`
		DeployID string `json:"deployId"`
	} `json:"data"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	var e envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, rec.Body.String())
	}
	return e
}

// blockingHook makes the before-hook wait for release, then end with status.
//
// The wait is bounded and the channel is closed when the test ends, so a failing assertion ends
// the test in seconds instead of leaving the hook, and the deploy waiting on it, blocked.
func blockingHook(t *testing.T, h *deployHarness, release chan struct{}, status string) {
	t.Helper()
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	h.runner.before = func(_ context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		select {
		case <-release:
			return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: status}, nil
		case <-time.After(10 * time.Second):
			return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusFailed}, nil
		}
	}
}

// TestHookLongerThanTheRequestStillDeploys: the stack has a before-hook, so the request is answered
// 202 with the history id, the request context ends while the hook is still running, and the deploy
// still goes ahead once the hook passes.
func TestHookLongerThanTheRequestStillDeploys(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	release := make(chan struct{})
	blockingHook(t, h, release, wfc.StatusCompleted)

	reqCtx, cancel := context.WithCancel(context.Background())
	rec := h.post(reqCtx, "/stacks/web/up?env=envBBB")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	e := decode(t, rec)
	if !e.Data.Async || e.Data.DeployID == "" {
		t.Fatalf("the 202 must carry the deploy id: %+v", e)
	}
	if got := waitDeploy(t, h.svc, "web", deployBeforeHook); got.ID != e.Data.DeployID {
		t.Fatalf("the polled row %s is not the one the 202 named, %s", got.ID, e.Data.DeployID)
	}
	cancel() // the request is over; the hook is still running
	close(release)

	rowDone := waitDeploy(t, h.svc, "web", deploySucceeded)
	if rowDone.BeforeRunID != "run-before" || len(h.ran) == 0 {
		t.Fatalf("the deploy must go ahead after the request ended: %+v ran=%v", rowDone, h.ran)
	}
}

func TestHookLongerThanTheRequestStillRefusesInRefuseMode(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	release := make(chan struct{})
	blockingHook(t, h, release, wfc.StatusFailed)

	reqCtx, cancel := context.WithCancel(context.Background())
	if rec := h.post(reqCtx, "/stacks/web/up?env=envBBB"); rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	cancel()
	close(release)

	rec := waitDeploy(t, h.svc, "web", deployRefused)
	if rec.BeforeRunID != "run-before" || rec.ErrorCode != string(ErrStackDeployRefusedByHook) || len(h.ran) != 0 {
		t.Fatalf("a refused background deploy must not run compose: %+v ran=%v", rec, h.ran)
	}
}

func TestStackWithoutABeforeHookIsDeployedInTheRequest(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{AfterWorkflowID: "wf-after"})
	rec := h.post(context.Background(), "/stacks/web/up?env=envBBB")
	if rec.Code != http.StatusOK || len(h.ran) == 0 {
		t.Fatalf("no before-hook means no background job: status %d ran=%v", rec.Code, h.ran)
	}
}

func TestSecondRequestWhileTheHookWaitsIsRefusedInProgress(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	release := make(chan struct{})
	blockingHook(t, h, release, wfc.StatusCompleted)
	first := h.post(context.Background(), "/stacks/web/up?env=envBBB")
	if first.Code != http.StatusAccepted {
		t.Fatalf("first request: %d", first.Code)
	}
	second := h.post(context.Background(), "/stacks/web/up?env=envBBB")
	if e := decode(t, second); second.Code != http.StatusConflict || e.Code != string(ErrStackDeployInProgress) {
		t.Fatalf("second request = %d %+v, want 409 %s", second.Code, e, ErrStackDeployInProgress)
	}
	close(release)
	id := decode(t, first).Data.DeployID
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, r := range mustHistory(t, h.svc, "web") {
			if r.ID == id && r.Status == deploySucceeded {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the first deploy never succeeded: %+v", mustHistory(t, h.svc, "web"))
}

// TestWarnModeNeverRunsComposeOnACancelledContext: a context that ended while the hook ran (a
// shutdown) must not start compose, even in warn mode where a failed hook is not a refusal.
func TestWarnModeNeverRunsComposeOnACancelledContext(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before", BeforeOnFailure: OnFailureWarn})
	ctx, cancel := context.WithCancel(asUser(context.Background()))
	h.runner.before = func(_ context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		cancel()
		return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusFailed}, nil
	}
	res := h.svc.Up(ctx, "web")
	if res.Success || len(h.ran) != 0 {
		t.Fatalf("compose ran on a cancelled context: %+v ran=%v", res, h.ran)
	}
	rec := mustHistory(t, h.svc, "web")[0]
	if rec.Status != deployFailed || !strings.Contains(rec.ErrorDetail, "cancelled") || rec.BeforeOutcome != "failed" {
		t.Fatalf("record = %+v", rec)
	}
}

func TestComposeFailureKeepsItsDetailOnTheHistoryRow(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.failed = true
	h.svc.Up(context.Background(), "web")
	if rec := mustHistory(t, h.svc, "web")[0]; rec.Status != deployFailed || rec.ErrorDetail == "" {
		t.Fatalf("a failed deploy must keep its reason for the screen: %+v", rec)
	}
}

func TestSettingHooksNeedsWorkflowsRun(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	in := DeployHooks{BeforeWorkflowID: "wf-before"}
	h.svc.SetPermissionChecker(fakePerms{allowed: false})
	if _, err := h.svc.SetDeployHooks(asUser(context.Background()), "web", in); !errors.Is(err, ErrHooksForbidden) {
		t.Fatalf("without workflows.run: %v", err)
	}
	if _, err := h.svc.SetDeployHooks(asUser(context.Background()), "web", DeployHooks{AfterWorkflowID: "wf-after"}); !errors.Is(err, ErrHooksForbidden) {
		t.Fatalf("an after hook is a workflow run too: %v", err)
	}
	if _, err := h.svc.SetDeployHooks(context.Background(), "web", in); !errors.Is(err, ErrHooksForbidden) {
		t.Fatalf("no signed-in user: %v", err)
	}
	if _, err := h.svc.SetDeployHooks(asUser(context.Background()), "web", DeployHooks{}); err != nil {
		t.Fatalf("removing hooks names no workflow and needs no run grant: %v", err)
	}
	h.svc.SetPermissionChecker(nil)
	if _, err := h.svc.SetDeployHooks(asUser(context.Background()), "web", in); !errors.Is(err, ErrHooksForbidden) {
		t.Fatalf("with no checker the service fails closed: %v", err)
	}
	h.svc.SetPermissionChecker(fakePerms{allowed: true})
	if _, err := h.svc.SetDeployHooks(asUser(context.Background()), "web", in); err != nil {
		t.Fatalf("with workflows.run: %v", err)
	}
}

// TestHooksRouteIsGatedByWorkflowsRun runs the real RBAC gates the PUT route uses: a role that
// manages hooks and lists workflows but cannot run them is refused with 403.
func TestHooksRouteIsGatedByWorkflowsRun(t *testing.T) {
	svc := newListTestService(t)
	for _, u := range []string{"u-run", "u-norun"} {
		if _, err := svc.db.Exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u); err != nil {
			t.Fatal(err)
		}
	}
	for id, perms := range map[string]string{
		"role-run":   `["stacks.hooks.manage","workflows.view","workflows.run"]`,
		"role-norun": `["stacks.hooks.manage","workflows.view"]`,
	} {
		if _, err := svc.db.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, id, id, perms); err != nil {
			t.Fatal(err)
		}
	}
	for user, role := range map[string]string{"u-run": "role-run", "u-norun": "role-norun"} {
		if _, err := svc.db.Exec(`INSERT INTO user_roles (id, user_id, role_id) VALUES (?, ?, ?)`, "ur-"+user, user, role); err != nil {
			t.Fatal(err)
		}
	}
	r := chi.NewRouter()
	r.With(deployHooksWriteGates(rbac.NewService(svc.db))...).Put("/stacks/{name}/hooks", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	for user, want := range map[string]int{"u-run": http.StatusNoContent, "u-norun": http.StatusForbidden} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/stacks/web/hooks", nil).WithContext(
			context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d: %s", user, rec.Code, want, rec.Body.String())
		}
	}
}

// TestMigrationGrantsHooksKeyOnlyToRolesWithBothKeys re-runs migration 174 over roles and presets
// of every shape: only one holding stacks.manage and workflows.run gains stacks.hooks.manage, and
// running it twice adds nothing more.
func TestMigrationGrantsHooksKeyOnlyToRolesWithBothKeys(t *testing.T) {
	svc := newListTestService(t)
	sqlText, err := migrationFiles.ReadFile("migrations/174_stack_deploy_hooks.sql")
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{
		"both":      `["stacks.manage","workflows.run"]`,
		"manage":    `["stacks.manage"]`,
		"run":       `["workflows.run"]`,
		"has":       `["stacks.manage","workflows.run","stacks.hooks.manage"]`,
		"unrelated": `["containers.view"]`,
	}
	for id, perms := range roles {
		if _, err := svc.db.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, "r-"+id, "r-"+id, perms); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.db.Exec(`INSERT INTO role_presets (id, key, name, permissions) VALUES (?, ?, ?, ?)`, "p-"+id, "k-"+id, "p-"+id, perms); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := svc.db.Exec(string(sqlText)); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	want := map[string]int{"both": 1, "manage": 0, "run": 0, "has": 1, "unrelated": 0}
	for id, n := range want {
		for _, table := range []string{"roles", "role_presets"} {
			prefix := map[string]string{"roles": "r-", "role_presets": "p-"}[table]
			var got int
			q := `SELECT COUNT(*) FROM ` + table + ` WHERE id = ? AND EXISTS (SELECT 1 FROM json_each(permissions) WHERE value = 'stacks.hooks.manage')`
			if err := svc.db.QueryRow(q, prefix+id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != n {
				t.Errorf("%s %s: holds stacks.hooks.manage = %d, want %d", table, id, got, n)
			}
		}
	}
	var dup int
	if err := svc.db.QueryRow(`SELECT COUNT(*) FROM json_each((SELECT permissions FROM roles WHERE id = 'r-both')) WHERE value = 'stacks.hooks.manage'`).Scan(&dup); err != nil || dup != 1 {
		t.Fatalf("the grant must be idempotent: %d, %v", dup, err)
	}
}

func TestRestartStackHooksMatchTheEnvironment(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web") // lives in envBBB
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	h.runner.outcome(wfc.StatusFailed)
	ctx := asUser(context.Background())

	// A same-named stack in another environment: whatever the daemon says, no hook may run.
	otherErr := h.svc.RestartStack(ctx, "envAAA", "web")
	t.Logf("restart in the other environment: %v", otherErr)
	if len(h.runner.timeouts) != 0 || len(mustHistory(t, h.svc, "web")) != 0 {
		t.Fatalf("a restart in another environment ran the hook of envBBB's stack: %v", h.runner.timeouts)
	}
	err := h.svc.RestartStack(ctx, "envBBB", "web")
	var ref *HookRefusal
	if !errors.As(err, &ref) || ref.Code != ErrStackDeployRefusedByHook {
		t.Fatalf("a restart in the stack's own environment must run its hook, got %v", err)
	}
}

// TestAutomatedDeploysAreCapped: a stack deployed by hook or deploy-event workflow runs more than
// three times in ten minutes is looping through other stacks, and the next such deploy is refused
// and audited. An interactive deploy, another stack and an old window are not counted.
func TestAutomatedDeploysAreCapped(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.stack(t, "api")
	h.hub.SetAuditor(audit.NewLogger(h.svc.db, "test-secret"))
	auto := stacksc.WithAutomated(asUser(context.Background()), stacksc.OriginEvent)

	for i := 1; i <= maxAutomatedDeploys; i++ {
		if res := h.svc.Up(auto, "web"); !res.Success {
			t.Fatalf("automated deploy %d should pass: %+v", i, res)
		}
	}
	res := h.svc.Up(auto, "web")
	if res.Success || res.HookRefusal == nil || res.HookRefusal.Code != ErrStackDeployHookRecursion || res.HookRefusal.Outcome != "rate_limited" {
		t.Fatalf("the fourth automated deploy must be refused: %+v", res)
	}
	if res := h.svc.Up(asUser(context.Background()), "web"); !res.Success {
		t.Fatalf("an interactive deploy is never capped: %+v", res)
	}
	if res := h.svc.Up(auto, "api"); !res.Success {
		t.Fatalf("the cap is per stack: %+v", res)
	}
	var audited int
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && audited == 0 {
		if err := h.svc.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'stack.deploy_refused_by_hook' AND details LIKE '%rate_limited%'`).Scan(&audited); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if audited != 1 {
		t.Fatalf("the refusal must be audited, rows = %d", audited)
	}
	old := time.Now().Add(-2 * automatedWindow).UTC().Format(time.RFC3339)
	if _, err := h.svc.db.Exec(`UPDATE stack_deploys SET started_at = ? WHERE stack_name = 'web'`, old); err != nil {
		t.Fatal(err)
	}
	if res := h.svc.Up(auto, "web"); !res.Success {
		t.Fatalf("deploys older than the window must not count: %+v", res)
	}
	if recs := mustHistory(t, h.svc, "web"); recs[0].Origin != stacksc.OriginEvent {
		t.Fatalf("the origin must be recorded: %+v", recs[0])
	}
}

// TestWorkflowDeployGoesThroughEventsHooksAndTheRecursionGuard is the stacks half of the
// stack-deploy node: its deploy fires the events and the stack's hooks, never takes over a stack
// somebody else manages, and a hook workflow that deploys its own stack through it is refused.
func TestWorkflowDeployGoesThroughEventsHooksAndTheRecursionGuard(t *testing.T) {
	h := newDeployHarness(t)
	ctx := asUser(context.Background())
	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "wfstack", hookCompose); err != nil {
		t.Fatal(err)
	}
	phase, d := h.next(t)
	if phase != "started" || d.Action != stacksc.ActionWorkflow || d.StackName != "wfstack" {
		t.Fatalf("first event = %s %+v", phase, d)
	}
	if phase, _ = h.next(t); phase != "deployed" {
		t.Fatalf("second event = %s", phase)
	}

	h.stack(t, "mine")
	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "mine", hookCompose); !errors.Is(err, ErrStackNotOwned) {
		t.Fatalf("a stack an operator manages must not be taken over: %v", err)
	}

	h.setHooks(t, "wfstack", DeployHooks{BeforeWorkflowID: "wf-before"})
	h.runner.outcome(wfc.StatusFailed)
	var ref *HookRefusal
	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "wfstack", hookCompose); !errors.As(err, &ref) || ref.Code != ErrStackDeployRefusedByHook {
		t.Fatalf("the stack's before-hook must apply to a workflow deploy: %v", err)
	}

	var nested error
	h.runner.before = func(c context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		_, nested = h.svc.DeployForWorkflow(c, "envBBB", "wfstack", hookCompose)
		return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusCompleted}, nil
	}
	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "wfstack", hookCompose); err != nil {
		t.Fatal(err)
	}
	if !errors.As(nested, &ref) || ref.Code != ErrStackDeployHookRecursion {
		t.Fatalf("a hook workflow deploying its own stack through the node must be refused: %v", nested)
	}
}

func TestRefusalMessageNamesTheWorkflow(t *testing.T) {
	ref := &HookRefusal{Code: ErrStackDeployRefusedByHook, Outcome: "timeout", WorkflowID: "wf1", WorkflowName: "Back up the database", RunID: "run-9"}
	rec := httptest.NewRecorder()
	writeHookRefusal(rec, httptest.NewRequest(http.MethodPost, "/", nil), ref)
	if e := decode(t, rec); !strings.Contains(e.Error, `"Back up the database"`) || strings.Contains(e.Error, "%!") {
		t.Fatalf("message = %q", e.Error)
	}
	rec = httptest.NewRecorder()
	writeHookRefusal(rec, httptest.NewRequest(http.MethodPost, "/", nil), &HookRefusal{Code: ErrStackDeployInProgress, Outcome: "in_progress"})
	if e := decode(t, rec); e.Code != string(ErrStackDeployInProgress) || strings.Contains(e.Error, "%!") {
		t.Fatalf("in-progress = %+v", e)
	}
}
