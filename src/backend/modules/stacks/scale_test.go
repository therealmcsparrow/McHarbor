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
	"testing"

	"github.com/moby/moby/client"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

const scaleCompose = `services:
  web:
    image: nginx
    ports:
      - "80"
      - "8000-8010:80"
  api:
    image: api
    container_name: api-fixed
  db:
    image: postgres
    ports:
      - "127.0.0.1:5432:5432"
  edge:
    image: caddy
    ports:
      - target: 80
        published: 8080
  host:
    image: x
    network_mode: host
  worker:
    image: worker
`

func TestScalableServicesRefusesContainerNameAndFixedPorts(t *testing.T) {
	got := map[string]string{}
	svcs, err := scalableServices(scaleCompose)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range svcs {
		got[s.Name] = s.Refusal
	}
	want := map[string]string{
		"web": "", "worker": "",
		"api": stacksc.RefusalContainerName, "db": stacksc.RefusalFixedPorts,
		"edge": stacksc.RefusalFixedPorts, "host": stacksc.RefusalFixedPorts,
	}
	for name, refusal := range want {
		if got[name] != refusal {
			t.Errorf("service %s refusal = %q, want %q", name, got[name], refusal)
		}
	}
}

func TestScalableServicesRejectsBrokenYAML(t *testing.T) {
	if _, err := scalableServices("services: [unclosed"); err == nil {
		t.Fatal("broken compose was accepted")
	}
}

func scaleHarness(t *testing.T, compose string) *deployHarness {
	t.Helper()
	h := newDeployHarness(t)
	createStackOn(t, h.svc, "shop", "envBBB", compose)
	return h
}

func TestScaleRunsComposeUpWithScaleFlagWithoutRecreate(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	err := h.svc.Scale(context.Background(), stacksc.ScaleRequest{StackName: "shop", Service: "worker", Replicas: 3, Actor: "autoscaler", Reason: "cpu 91% over 70%"})
	if err != nil {
		t.Fatalf("Scale: %v", err)
	}
	if len(h.ran) != 1 {
		t.Fatalf("compose ran %d times: %v", len(h.ran), h.ran)
	}
	line := h.ran[0]
	for _, part := range []string{"up -d", "--no-deps", "--no-recreate", "--scale worker=3", " worker"} {
		if !strings.Contains(line, part) {
			t.Errorf("compose line %q lacks %q", line, part)
		}
	}
}

func TestScaleRecordsHistoryAndPublishesScaledNotDeployHooks(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	h.setHooks(t, "shop", DeployHooks{BeforeWorkflowID: "wf-before"})
	scaled := make(chan stacksc.Scaled, 1)
	if _, err := hooks.Subscribe(h.hub.Bus(), stacksc.ScaledEvent, func(_ context.Context, e stacksc.Scaled) { scaled <- e }); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Scale(context.Background(), stacksc.ScaleRequest{StackName: "shop", Service: "worker", Replicas: 2, Actor: "autoscaler", Reason: "memory 88% over 80%"}); err != nil {
		t.Fatalf("Scale: %v", err)
	}
	h.quiet(t) // no deploy_started, deployed or failed event
	h.runner.mu.Lock()
	ranBefore := len(h.runner.inputs)
	h.runner.mu.Unlock()
	if ranBefore != 0 {
		t.Fatal("a scale ran the before-deploy hook")
	}
	e := <-scaled
	if e.To != 2 || e.Service != "worker" || e.Actor != "autoscaler" || e.StackName != "shop" {
		t.Fatalf("scaled event = %+v", e)
	}
	recs := mustHistory(t, h.svc, "shop")
	if len(recs) == 0 || recs[0].Action != string(stacksc.ActionScale) || recs[0].Status != deploySucceeded ||
		recs[0].Actor != "autoscaler" || !strings.Contains(recs[0].Detail, "worker") || !strings.Contains(recs[0].Detail, "memory 88%") {
		t.Fatalf("history = %+v", recs)
	}
}

func TestScaleRefusesNonScalableService(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	for svc, reason := range map[string]string{"api": stacksc.RefusalContainerName, "db": stacksc.RefusalFixedPorts} {
		err := h.svc.Scale(context.Background(), stacksc.ScaleRequest{StackName: "shop", Service: svc, Replicas: 2})
		var ns *stacksc.NotScalableError
		if !errors.As(err, &ns) || ns.Reason != reason {
			t.Fatalf("service %s: err = %v, want NotScalableError %s", svc, err, reason)
		}
	}
	if len(h.ran) != 0 {
		t.Fatalf("compose ran for a refused service: %v", h.ran)
	}
}

func TestScaleRejectsOutOfRangeAndUnknown(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	ctx := context.Background()
	for _, n := range []int{-1, stacksc.MaxScaleReplicas + 1} {
		if err := h.svc.Scale(ctx, stacksc.ScaleRequest{StackName: "shop", Service: "worker", Replicas: n}); !errors.Is(err, stacksc.ErrScaleInvalid) {
			t.Errorf("replicas %d: err = %v", n, err)
		}
	}
	if err := h.svc.Scale(ctx, stacksc.ScaleRequest{StackName: "shop", Service: "ghost", Replicas: 2}); !errors.Is(err, stacksc.ErrStackNotFound) {
		t.Errorf("unknown service: err = %v", err)
	}
	if err := h.svc.Scale(ctx, stacksc.ScaleRequest{StackName: "nope", Service: "worker", Replicas: 2}); !errors.Is(err, stacksc.ErrStackNotFound) {
		t.Errorf("unknown stack: err = %v", err)
	}
}

func TestScaleFailureIsRecordedAndNotPublished(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	h.failed = true
	if err := h.svc.Scale(context.Background(), stacksc.ScaleRequest{StackName: "shop", Service: "worker", Replicas: 2, Actor: "autoscaler"}); err == nil {
		t.Fatal("a failed compose returned no error")
	}
	recs := mustHistory(t, h.svc, "shop")
	if len(recs) == 0 || recs[0].Action != string(stacksc.ActionScale) || recs[0].Status != deployFailed {
		t.Fatalf("history = %+v", recs)
	}
}

func TestDescribeListsServicesWithRefusals(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	info, err := h.svc.Describe(context.Background(), "shop")
	if err != nil || info == nil || info.Name != "shop" || info.EnvironmentID != "envBBB" || len(info.Services) != 6 {
		t.Fatalf("Describe = %+v, %v", info, err)
	}
	if none, err := h.svc.Describe(context.Background(), "ghost"); err != nil || none != nil {
		t.Fatalf("Describe(unknown) = %+v, %v", none, err)
	}
}

func TestDescribeRefusesEveryServiceOfTheStackThatRunsMcHarbor(t *testing.T) {
	prev := runningInContainer
	runningInContainer = func() bool { return true }
	t.Cleanup(func() { runningInContainer = prev })
	svc, _ := sgService(t)
	// McHarbor finds its own container by the name "mcharbor" when it has no better guess.
	own := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/containers/mcharbor") {
			sgWrite(w, `{"Id":"`+sgSelfID+`","Name":"/harbor-app-1","Config":{"Image":"custom:1","Labels":{"com.docker.compose.project":"harbor"}},"Mounts":[]}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		sgWrite(w, `{"message":"not found"}`)
	}))
	t.Cleanup(own.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(own.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	svc.dockerPool.SetClient("envAAA", cli)
	createStackOn(t, svc, "harbor", "envAAA", scaleCompose)
	createStackOn(t, svc, "web", "envAAA", scaleCompose)

	harbor, err := svc.Describe(context.Background(), "harbor")
	if err != nil || harbor == nil {
		t.Fatalf("Describe(harbor) = %+v, %v", harbor, err)
	}
	for _, s := range harbor.Services {
		if s.Refusal != stacksc.RefusalSelf {
			t.Errorf("service %s of McHarbor's own stack has refusal %q, want %q", s.Name, s.Refusal, stacksc.RefusalSelf)
		}
	}
	web, err := svc.Describe(context.Background(), "web")
	if err != nil || web == nil {
		t.Fatalf("Describe(web) = %+v, %v", web, err)
	}
	for _, s := range web.Services {
		if s.Refusal == stacksc.RefusalSelf {
			t.Errorf("service %s of an ordinary stack was marked as McHarbor's own", s.Name)
		}
	}
}

func TestScaleIsRefusedWhileADeployRunsAndADeployWhileAScaleRuns(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	ctx := context.Background()
	id := h.svc.StackIDByName(ctx, "shop")
	req := stacksc.ScaleRequest{StackName: "shop", Service: "worker", Replicas: 2, Actor: "autoscaler"}

	// A deploy is running compose: the scale is skipped and runs nothing.
	if !h.hub.beginDeploy(id) {
		t.Fatal("beginDeploy refused with nothing running")
	}
	if err := h.svc.Scale(ctx, req); !errors.Is(err, stacksc.ErrScaleBusy) {
		t.Fatalf("scale during a deploy: err = %v, want ErrScaleBusy", err)
	}
	if len(h.ran) != 0 {
		t.Fatalf("a skipped scale ran compose: %v", h.ran)
	}
	h.hub.endDeploy(id)

	// A deploy waiting on its before-hook holds the same busy flag.
	if !h.hub.claim(id) {
		t.Fatal("claim refused with nothing running")
	}
	if err := h.svc.Scale(ctx, req); !errors.Is(err, stacksc.ErrScaleBusy) {
		t.Fatalf("scale during a before-hook: err = %v, want ErrScaleBusy", err)
	}
	h.hub.release(id)

	// While a scale runs, a deploy is refused as in progress and runs no compose.
	h.svc.composeRunner = func(cmd *exec.Cmd) error {
		res := h.svc.Up(ctx, "shop")
		if res.Success || res.HookRefusal == nil || res.HookRefusal.Code != ErrStackDeployInProgress {
			t.Errorf("deploy during a scale: %+v", res)
		}
		h.ran = append(h.ran, strings.Join(cmd.Args, " "))
		return nil
	}
	if err := h.svc.Scale(ctx, req); err != nil {
		t.Fatalf("scale: %v", err)
	}
	if len(h.ran) != 1 {
		t.Fatalf("compose ran %d times, want only the scale: %v", len(h.ran), h.ran)
	}
	// And the stack is free again afterwards.
	if !h.hub.beginDeploy(id) {
		t.Fatal("the stack stayed busy after the scale")
	}
	h.hub.endDeploy(id)
}
