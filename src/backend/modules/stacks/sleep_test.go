// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

func TestSleepRunsComposeStopRecordsHistoryAndPublishesSlept(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	slept := make(chan stacksc.Power, 1)
	if _, err := hooks.Subscribe(h.hub.Bus(), stacksc.SleptEvent, func(_ context.Context, p stacksc.Power) { slept <- p }); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Sleep(context.Background(), stacksc.PowerRequest{StackName: "shop", Actor: "stack-sleep", Reason: "no requests for 15 minutes"}); err != nil {
		t.Fatalf("Sleep: %v", err)
	}
	if len(h.ran) != 1 || !strings.Contains(h.ran[0], " stop") || strings.Contains(h.ran[0], " down") {
		t.Fatalf("compose ran %v, want one stop", h.ran)
	}
	recs := mustHistory(t, h.svc, "shop")
	if len(recs) == 0 || recs[0].Action != string(stacksc.ActionSleep) || recs[0].Status != deploySucceeded ||
		recs[0].Actor != "stack-sleep" || !strings.Contains(recs[0].Detail, "no requests for 15 minutes") {
		t.Fatalf("history = %+v", recs)
	}
	select {
	case p := <-slept:
		if p.StackName != "shop" || p.EnvironmentID != "envBBB" || p.Actor != "stack-sleep" {
			t.Fatalf("slept event = %+v", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no stacks.slept event")
	}
	h.quiet(t)
}

func TestWakeRunsComposeStartAndPublishesWokeOnceTheStackIsFree(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	id := h.svc.StackIDByName(context.Background(), "shop")
	free := make(chan bool, 1)
	if _, err := hooks.Subscribe(h.hub.Bus(), stacksc.WokeEvent, func(_ context.Context, _ stacksc.Power) {
		// A subscriber that scales at once must find the busy flag released.
		ok := h.hub.beginScale(id)
		if ok {
			h.hub.endScale(id)
		}
		free <- ok
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Wake(context.Background(), stacksc.PowerRequest{StackName: "shop", Actor: "visitor"}); err != nil {
		t.Fatalf("Wake: %v", err)
	}
	if len(h.ran) != 1 || !strings.Contains(h.ran[0], " start") {
		t.Fatalf("compose ran %v, want one start", h.ran)
	}
	recs := mustHistory(t, h.svc, "shop")
	if len(recs) == 0 || recs[0].Action != string(stacksc.ActionWake) || recs[0].Status != deploySucceeded {
		t.Fatalf("history = %+v", recs)
	}
	select {
	case ok := <-free:
		if !ok {
			t.Fatal("stacks.woke was delivered while the stack was still busy")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no stacks.woke event")
	}
}

func TestSleepIsSkippedWhileADeployRuns(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	id := h.svc.StackIDByName(context.Background(), "shop")
	if !h.hub.beginDeploy(id) {
		t.Fatal("beginDeploy refused with nothing running")
	}
	defer h.hub.endDeploy(id)
	for name, call := range map[string]func(context.Context, stacksc.PowerRequest) error{"sleep": h.svc.Sleep, "wake": h.svc.Wake} {
		if err := call(context.Background(), stacksc.PowerRequest{StackName: "shop"}); !errors.Is(err, stacksc.ErrScaleBusy) {
			t.Fatalf("%s during a deploy: err = %v, want ErrScaleBusy", name, err)
		}
	}
	if len(h.ran) != 0 {
		t.Fatalf("a skipped sleep ran compose: %v", h.ran)
	}
}

func TestSleepFailureIsRecordedAndNotPublished(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	h.failed = true
	slept := make(chan stacksc.Power, 1)
	if _, err := hooks.Subscribe(h.hub.Bus(), stacksc.SleptEvent, func(_ context.Context, p stacksc.Power) { slept <- p }); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Sleep(context.Background(), stacksc.PowerRequest{StackName: "shop"}); err == nil {
		t.Fatal("a failed compose stop returned no error")
	}
	recs := mustHistory(t, h.svc, "shop")
	if len(recs) == 0 || recs[0].Action != string(stacksc.ActionSleep) || recs[0].Status != deployFailed {
		t.Fatalf("history = %+v", recs)
	}
	select {
	case <-slept:
		t.Fatal("a failed sleep was published")
	case <-time.After(150 * time.Millisecond):
	}
}

func TestStackReadyWaitsForHealthchecksAndIgnoresFinishedJobs(t *testing.T) {
	running := func(status string, health container.HealthStatus) container.Summary {
		c := container.Summary{State: container.StateRunning, Status: status}
		if health != "" {
			c.Health = &container.HealthSummary{Status: health}
		}
		return c
	}
	exited := container.Summary{State: container.StateExited, Status: "Exited (0) 3 seconds ago"}
	cases := map[string]struct {
		list []container.Summary
		want bool
	}{
		"nothing runs":                  {[]container.Summary{exited}, false},
		"no healthcheck":                {[]container.Summary{running("Up 2 seconds", ""), exited}, true},
		"healthy":                       {[]container.Summary{running("Up 9 seconds (healthy)", container.Healthy)}, true},
		"starting":                      {[]container.Summary{running("Up 2 seconds (health: starting)", container.Starting)}, false},
		"unhealthy":                     {[]container.Summary{running("Up 1 minute (unhealthy)", container.Unhealthy)}, false},
		"starting, read from the text":  {[]container.Summary{running("Up 2 seconds (health: starting)", "")}, false},
		"one healthy, one still coming": {[]container.Summary{running("Up", container.Healthy), running("Up", container.Starting)}, false},
	}
	for name, c := range cases {
		if got := stackReady(c.list); got != c.want {
			t.Errorf("%s: stackReady = %v, want %v", name, got, c.want)
		}
	}
}

func TestSleepRefusesUnknownStack(t *testing.T) {
	h := scaleHarness(t, scaleCompose)
	if err := h.svc.Sleep(context.Background(), stacksc.PowerRequest{StackName: "ghost"}); !errors.Is(err, stacksc.ErrStackNotFound) {
		t.Fatalf("err = %v, want ErrStackNotFound", err)
	}
}

func TestSleepRefusesTheStackThatRunsMcHarbor(t *testing.T) {
	prev := runningInContainer
	runningInContainer = func() bool { return true }
	t.Cleanup(func() { runningInContainer = prev })
	h := newDeployHarness(t)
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
	h.svc.dockerPool.SetClient("envAAA", cli)
	createStackOn(t, h.svc, "harbor", "envAAA", scaleCompose)
	if err := h.svc.Sleep(context.Background(), stacksc.PowerRequest{StackName: "harbor"}); !errors.Is(err, stacksc.ErrStackIsSelf) {
		t.Fatalf("err = %v, want ErrStackIsSelf", err)
	}
	if len(h.ran) != 0 {
		t.Fatalf("compose ran for McHarbor's own stack: %v", h.ran)
	}
}
