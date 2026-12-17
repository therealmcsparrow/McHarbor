// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// sibling builds a second Service over the first one's database, as the composition root does
// for builds, the App Store, the reconciler and workflow nodes.
func (h *deployHarness) sibling(opts ...ServiceOption) *Service {
	s := NewService(h.svc.db, h.svc.dockerPool, h.svc.dataDir, h.svc.enc, opts...)
	s.composeRunner = h.svc.composeRunner
	return s
}

// TestEveryServiceBuiltFromTheHubTakesPart: two Services made with the same hub fire the same
// events, run the same hooks and share the busy flag; one made without a hub does none of that.
func TestEveryServiceBuiltFromTheHubTakesPart(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})
	other := h.sibling(WithDeployHub(h.hub))

	if res := other.Up(asUser(context.Background()), "web"); !res.Success {
		t.Fatalf("Up through the second service: %+v", res)
	}
	if phase, d := h.next(t); phase != "started" || d.StackName != "web" {
		t.Fatalf("the second service published %s %+v", phase, d)
	}
	if len(h.runner.timeouts) != 1 {
		t.Fatalf("the second service did not run the stack's before-hook: %v", h.runner.timeouts)
	}

	// While one service waits on the hook, the other is refused: the busy flag lives on the hub.
	entered, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	h.runner.before = func(_ context.Context, id string, _ map[string]any, _ time.Duration) (wfc.RunResult, error) {
		close(entered)
		select {
		case <-release:
		case <-time.After(10 * time.Second):
		}
		return wfc.RunResult{RunID: "run-before", WorkflowID: id, WorkflowName: "Back up the database", Status: wfc.StatusCompleted}, nil
	}
	done := make(chan *ComposeResult, 1)
	go func() { done <- h.svc.Up(asUser(context.Background()), "web") }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first deploy never reached its hook")
	}
	if res := other.Up(asUser(context.Background()), "web"); res.HookRefusal == nil || res.HookRefusal.Code != ErrStackDeployInProgress {
		t.Fatalf("a second service must see the first one's busy flag: %+v", res)
	}
	close(release)
	if res := <-done; !res.Success {
		t.Fatalf("the first deploy: %+v", res)
	}

	bare := h.sibling()
	before := len(h.runner.timeouts)
	if res := bare.Up(context.Background(), "web"); !res.Success {
		t.Fatalf("a service without a hub still deploys: %+v", res)
	}
	if len(h.runner.timeouts) != before {
		t.Fatal("a service built without the hub ran a hook")
	}
}

// TestOneHubsRunnerIsNotAnotherHubs: removing the runner takes hooks away from the services of
// that hub only, so nothing a test or a plugin does to one hub reaches the rest of the process.
func TestOneHubsRunnerIsNotAnotherHubs(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.setHooks(t, "web", DeployHooks{BeforeWorkflowID: "wf-before"})

	otherHub := NewDeployHub()
	otherRunner := &fakeRunner{names: h.runner.names}
	otherHub.Attach(nil, otherRunner, nil)
	other := h.sibling(WithDeployHub(otherHub))

	h.hub.SetRunner(nil)
	if h.svc.HooksAvailable() {
		t.Fatal("hooks must be unavailable on the hub whose runner was removed")
	}
	if !other.HooksAvailable() {
		t.Fatal("removing one hub's runner must not take hooks from another hub")
	}
	if res := other.Up(asUser(context.Background()), "web"); !res.Success || len(otherRunner.timeouts) != 1 {
		t.Fatalf("the other hub's service must still run the hook: %+v %v", res, otherRunner.timeouts)
	}
}

// TestLoopGuardFailsClosedWhenTheCountFails: a guard that cannot count must not wave a deploy
// through; it refuses with its own code, 503, and logs the cause.
func TestLoopGuardFailsClosedWhenTheCountFails(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	auto := stacksc.WithAutomated(asUser(context.Background()), stacksc.OriginEvent)
	if _, err := h.svc.db.Exec(`ALTER TABLE stack_deploys RENAME TO stack_deploys_away`); err != nil {
		t.Fatal(err)
	}
	res := h.svc.Up(auto, "web")
	if res.Success || res.HookRefusal == nil || res.HookRefusal.Code != ErrStackDeployLoopCheckFailed || res.HookRefusal.Outcome != "check_failed" {
		t.Fatalf("an automated deploy whose count failed must be refused: %+v", res)
	}
	if len(h.ran) != 0 {
		t.Fatalf("compose ran past a loop guard that could not count: %v", h.ran)
	}
	rec := httptest.NewRecorder()
	writeHookRefusal(rec, httptest.NewRequest(http.MethodPost, "/", nil), res.HookRefusal)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if e := decode(t, rec); e.Code != string(ErrStackDeployLoopCheckFailed) {
		t.Fatalf("code = %q", e.Code)
	}
	if res := h.svc.Up(asUser(context.Background()), "web"); !res.Success {
		t.Fatalf("an interactive deploy is not subject to the loop guard: %+v", res)
	}
	if _, err := h.svc.db.Exec(`ALTER TABLE stack_deploys_away RENAME TO stack_deploys`); err != nil {
		t.Fatal(err)
	}
	if res := h.svc.Up(auto, "web"); !res.Success {
		t.Fatalf("with the history back the automated deploy passes: %+v", res)
	}
}

func countStacksNamed(t *testing.T, h *deployHarness, name string) int {
	t.Helper()
	var n int
	if err := h.svc.db.QueryRow(`SELECT COUNT(*) FROM stacks WHERE name = ?`, name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func noDown(t *testing.T, ran []string) {
	t.Helper()
	for _, line := range ran {
		if strings.Contains(line, " down") {
			t.Fatalf("a deploy took something down: %s", line)
		}
	}
}

// TestSameNameInAnotherEnvironmentIsRefused: stack names are unique across environments (every
// /stacks/{name} route and permission check addresses a stack by name alone), so a deploy of a
// name that lives in another environment is refused, names that environment, and creates,
// redeploys and takes down nothing.
func TestSameNameInAnotherEnvironmentIsRefused(t *testing.T) {
	h := newDeployHarness(t)
	ctx := asUser(context.Background())
	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "twin", hookCompose); err != nil {
		t.Fatal(err)
	}
	var path string
	if err := h.svc.db.QueryRow(`SELECT project_path FROM stacks WHERE name = 'twin'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(path, "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	ranBefore := len(h.ran)

	for name, deploy := range map[string]func() (string, error){
		"workflow node": func() (string, error) {
			return h.svc.DeployForWorkflow(ctx, "envAAA", "twin", "services:\n  web:\n    image: busybox:latest\n")
		},
		"owned deploy": func() (string, error) {
			return h.svc.DeployOwnedStack(ctx, "envAAA", "twin", stacksc.WorkflowOwner, "services:\n  web:\n    image: busybox:latest\n")
		},
	} {
		_, err := deploy()
		var elsewhere *stacksc.StackElsewhereError
		if !errors.As(err, &elsewhere) || elsewhere.EnvironmentID != "envBBB" || elsewhere.EnvironmentName != "Other" || elsewhere.Name != "twin" {
			t.Fatalf("%s: want a refusal naming the environment where it lives, got %v", name, err)
		}
		if !strings.Contains(err.Error(), `"Other"`) || !strings.Contains(err.Error(), "remove it from that environment first") {
			t.Fatalf("%s: the message must name the environment and say how to move: %v", name, err)
		}
	}
	if countStacksNamed(t, h, "twin") != 1 {
		t.Fatal("a refused deploy inserted a second row with the same name")
	}
	if len(h.ran) != ranBefore {
		t.Fatalf("a refused deploy ran compose: %v", h.ran[ranBefore:])
	}
	noDown(t, h.ran)
	after, err := os.ReadFile(filepath.Join(path, "docker-compose.yml"))
	if err != nil || string(after) != string(before) {
		t.Fatalf("the stack where it lives was changed: %q, %v", after, err)
	}
	if err := h.svc.RemoveOwnedStack(ctx, "envAAA", "twin", stacksc.WorkflowOwner, false); !errors.As(err, new(*stacksc.StackElsewhereError)) {
		t.Fatalf("removing from the wrong environment must be refused, got %v", err)
	}
	if countStacksNamed(t, h, "twin") != 1 {
		t.Fatal("a refused removal deleted the stack")
	}
}

// TestRedeployInTheSameEnvironmentStillWorks: the refusal is only for another environment.
func TestRedeployInTheSameEnvironmentStillWorks(t *testing.T) {
	h := newDeployHarness(t)
	ctx := asUser(context.Background())
	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "twin", hookCompose); err != nil {
		t.Fatal(err)
	}
	next := "services:\n  web:\n    image: busybox:latest\n"
	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "twin", next); err != nil {
		t.Fatalf("a redeploy in the stack's own environment: %v", err)
	}
	if countStacksNamed(t, h, "twin") != 1 {
		t.Fatal("a redeploy created a second row")
	}
	var path string
	if err := h.svc.db.QueryRow(`SELECT project_path FROM stacks WHERE name = 'twin'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(path, "docker-compose.yml")); err != nil || string(got) != next {
		t.Fatalf("the redeploy did not write the new file: %q, %v", got, err)
	}
	noDown(t, h.ran)
	if err := h.svc.RemoveOwnedStack(ctx, "envBBB", "twin", stacksc.WorkflowOwner, false); err != nil {
		t.Fatalf("removing from its own environment: %v", err)
	}
	if countStacksNamed(t, h, "twin") != 0 {
		t.Fatal("the stack was not removed")
	}
}

// TestOperatorManagedStackIsRefusedAndNeverTakenDown: the workflow node does not overwrite a
// stack an operator manages in its environment, and a deploy of that name to another
// environment is refused as living elsewhere. Neither runs anything.
func TestOperatorManagedStackIsRefusedAndNeverTakenDown(t *testing.T) {
	h := newDeployHarness(t)
	ctx := asUser(context.Background())
	h.stack(t, "mine") // an operator's stack in envBBB
	h.ran = nil

	if _, err := h.svc.DeployForWorkflow(ctx, "envBBB", "mine", hookCompose); !errors.Is(err, ErrStackNotOwned) {
		t.Fatalf("the operator's stack must be refused in its own environment, got %v", err)
	}
	if _, err := h.svc.DeployForWorkflow(ctx, "envAAA", "mine", hookCompose); !errors.As(err, new(*stacksc.StackElsewhereError)) {
		t.Fatalf("the operator's stack must be refused from another environment as living elsewhere, got %v", err)
	}
	if len(h.ran) != 0 {
		t.Fatalf("a refused deploy ran compose: %v", h.ran)
	}
	if countStacksNamed(t, h, "mine") != 1 {
		t.Fatal("a refused deploy changed the stacks")
	}
	var owner string
	if err := h.svc.db.QueryRow(`SELECT COALESCE(managed_by, '') FROM stacks WHERE name = 'mine'`).Scan(&owner); err != nil || owner != "" {
		t.Fatalf("the operator's stack changed hands: %q, %v", owner, err)
	}
}

// TestStackElsewhereMessageExistsInEverySupportedLanguage: the refusal's code has a translation
// in each language that names both the stack and the environment.
func TestStackElsewhereMessageExistsInEverySupportedLanguage(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		msg := i18n.Tf(lang, ErrStackInOtherEnvironment, "web-app", "Old homelab")
		if !strings.Contains(msg, "web-app") || !strings.Contains(msg, "Old homelab") || strings.Contains(msg, "%!") {
			t.Fatalf("%s: %q", lang, msg)
		}
	}
}
