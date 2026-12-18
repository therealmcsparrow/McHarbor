// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// without removes the named container from what Docker lists, as stopping or removing it would.
func (g *rig) without(name string) containerInfo {
	for i, c := range g.eng.containers {
		if c.name() == name {
			g.eng.containers = slices.Delete(g.eng.containers, i, i+1)
			return c
		}
	}
	return containerInfo{}
}

func (g *rig) exposureList(t *testing.T, tunnelID string) []any {
	t.Helper()
	code, out, raw := g.call("GET", "/api/tunnel/tunnels/"+tunnelID+"/exposures?env=e1", nil, true)
	if code != http.StatusOK {
		t.Fatalf("list exposures: %d %s", code, raw)
	}
	return out["data"].([]any)
}

func (g *rig) events(name string) []map[string]any {
	var out []map[string]any
	for _, e := range g.audit.events {
		if e["event"] == name {
			out = append(out, e)
		}
	}
	return out
}

func TestADottedContainerNameIsNeverOfferedOrAccepted(t *testing.T) {
	stack := composeContainer("shop", "nas", 80)
	stack.Names = []string{"/nas.lan"}
	for name, tn := range map[string]Tunnel{
		"stack":       {Placement: PlacementStack, Stack: "shop"},
		"environment": {Placement: PlacementEnvironment},
	} {
		if got := targetsFor(tn, []containerInfo{stack, plain("my.app")}); len(got) != 0 {
			t.Errorf("%s: a container with a dot in its name was offered: %+v", name, got)
		}
	}

	for name, body := range map[string]map[string]any{"environment": cfCreate(), "stack": stackCfCreate()} {
		g := newRig(t)
		id := g.create(t, body)
		g.eng.containers = append(g.eng.containers, stack, plain("my.app"))
		for _, target := range []string{"nas.lan", "my.app"} {
			code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": target, "port": 80})
			want := "tunnel.target_dotted"
			if name == "stack" && target == "my.app" {
				want = "tunnel.invalid_target" // not a container of this stack at all
			}
			if code != http.StatusBadRequest || out["code"] != want {
				t.Errorf("%s tunnel, target %q: %d %v, want %s", name, target, code, out["code"], want)
			}
		}
		if len(g.prov.exposed) != 0 {
			t.Errorf("%s: a dotted name was published: %v", name, g.prov.exposed)
		}
	}
}

func TestACloudflareExposureIsSuspendedWhenItsContainerGoesAndResumesWhenItIsBack(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80})
	if g.prov.exposed["app.example.com"] != "http://web:80" {
		t.Fatalf("setup: %v", g.prov.exposed)
	}

	web := g.without("shop-web-1")
	list := g.exposureList(t, id)
	row := list[0].(map[string]any)
	if row["suspended"] != true || row["container"] != "shop-web-1" {
		t.Fatalf("exposure after the container went: %v", row)
	}
	if g.prov.exposed["app.example.com"] != suspendedService {
		t.Fatalf("the ingress rule was not switched to 503: %v", g.prov.exposed)
	}
	if len(g.prov.unexposed) != 0 {
		t.Fatalf("a suspension must keep the hostname and the DNS record: %v", g.prov.unexposed)
	}
	sus := g.events("plugin.tunnel.exposure.suspended")
	if len(sus) != 1 || sus[0]["hostname"] != "app.example.com" || sus[0]["container"] != "shop-web-1" || sus[0]["stack"] != "shop" {
		t.Fatalf("suspension audit = %v", sus)
	}

	// Still gone on the next pass: nothing happens twice.
	g.exposureList(t, id)
	if len(g.events("plugin.tunnel.exposure.suspended")) != 1 || len(g.prov.switched) != 1 {
		t.Fatalf("suspended twice: %v %v", g.events("plugin.tunnel.exposure.suspended"), g.prov.switched)
	}

	// The hostname provider reports it as failed with a translated reason naming the container.
	_, out, _ := g.call("GET", "/api/tunnel/hostnames?env=e1&hostname=app.example.com", nil, true)
	st := out["data"].(map[string]any)
	if st["status"] != "failed" || st["code"] != "tunnel.target_missing" || !strings.Contains(st["detail"].(string), "shop-web-1") {
		t.Fatalf("hostname state = %v", st)
	}

	g.eng.containers = append(g.eng.containers, web)
	row = g.exposureList(t, id)[0].(map[string]any)
	if row["suspended"] != false || g.prov.exposed["app.example.com"] != "http://web:80" {
		t.Fatalf("exposure after the container came back: %v / %v", row, g.prov.exposed)
	}
	if len(g.events("plugin.tunnel.exposure.resumed")) != 1 {
		t.Fatalf("resume was not audited: %v", g.audit.events)
	}
}

func TestADifferentContainerDoesNotResumeAnExposure(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80})
	web := g.without("shop-web-1")
	g.exposureList(t, id)

	// Same service, another container name; and the same name in another project.
	g.eng.containers = append(g.eng.containers, composeContainer("shop", "web", 80))
	g.eng.containers[len(g.eng.containers)-1].Names = []string{"/shop-web-2"}
	stranger := composeContainer("other", "web", 80)
	stranger.Names = []string{"/shop-web-1"}
	g.eng.containers = append(g.eng.containers, stranger)
	if row := g.exposureList(t, id)[0].(map[string]any); row["suspended"] != true {
		t.Fatalf("a different container resumed the exposure: %v", row)
	}
	if g.prov.exposed["app.example.com"] != suspendedService {
		t.Fatalf("the rule was switched back to a stranger: %v", g.prov.exposed)
	}

	g.eng.containers = append(g.eng.containers[:len(g.eng.containers)-1], web)
	if row := g.exposureList(t, id)[0].(map[string]any); row["suspended"] != false {
		t.Fatalf("the same container did not resume it: %v", row)
	}
}

func TestAnEnvironmentExposureResumesByReattachingTheSameContainer(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 8080})
	attached := len(g.eng.connected)

	web := g.without("web")
	if row := g.exposureList(t, id)[0].(map[string]any); row["suspended"] != true {
		t.Fatalf("not suspended: %v", row)
	}
	g.eng.containers = append(g.eng.containers, web) // recreated: no longer on the tunnel network
	if row := g.exposureList(t, id)[0].(map[string]any); row["suspended"] != false {
		t.Fatalf("not resumed: %v", row)
	}
	if len(g.eng.connected) != attached+1 || g.eng.connected[len(g.eng.connected)-1] != "web" {
		t.Fatalf("the container was not attached to the tunnel network again: %v", g.eng.connected)
	}
}

func TestATailscaleExposureStopsBeingServedWhileSuspended(t *testing.T) {
	g := newRig(t)
	id := g.create(t, tsCreate())
	g.expose(id, map[string]any{"hostname": "shop.tail1234.ts.net", "target": "web", "port": 80})
	g.expose(id, map[string]any{"hostname": "shop.tail1234.ts.net", "target": "api", "port": 80})

	web := g.without("shop-web-1")
	g.exposureList(t, id)
	serve := string(g.eng.files[len(g.eng.files)-1].Body)
	if strings.Contains(serve, "http://web:80") || !strings.Contains(serve, "http://api:80") {
		t.Fatalf("serve config while suspended = %s", serve)
	}
	if len(g.events("plugin.tunnel.exposure.suspended")) != 1 {
		t.Fatalf("audit = %v", g.audit.events)
	}

	g.eng.containers = append(g.eng.containers, web)
	g.exposureList(t, id)
	if serve := string(g.eng.files[len(g.eng.files)-1].Body); !strings.Contains(serve, "http://web:80") {
		t.Fatalf("serve config after resume = %s", serve)
	}
}

func TestTheJanitorSuspendsTailscaleButLeavesCloudflareForAUserPass(t *testing.T) {
	g := newRig(t)
	cf := g.create(t, stackCfCreate())
	ts := g.create(t, tsCreate())
	g.expose(cf, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80})
	g.expose(ts, map[string]any{"hostname": "shop.tail1234.ts.net", "target": "api", "port": 80})
	g.without("shop-web-1")
	g.without("shop-api-1")

	g.svc.ReconcileAll(context.Background())
	if g.prov.exposed["app.example.com"] != "http://web:80" || len(g.prov.switched) != 0 {
		t.Fatalf("the janitor has no user to read the API token with, yet touched Cloudflare: %v", g.prov.switched)
	}
	if serve := string(g.eng.files[len(g.eng.files)-1].Body); strings.Contains(serve, "http://api:80") {
		t.Fatalf("the janitor left a stale Tailscale target served: %s", serve)
	}
	if sus := g.events("plugin.tunnel.exposure.suspended"); len(sus) != 1 || sus[0]["username"] != "system" {
		t.Fatalf("the janitor's suspension must be audited as the system: %v", sus)
	}

	g.exposureList(t, cf) // the next request with a user finishes the Cloudflare side
	if g.prov.exposed["app.example.com"] != suspendedService {
		t.Fatalf("the user pass did not switch the rule: %v", g.prov.exposed)
	}
}

func TestNothingChangesWhenDockerCannotBeListed(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80})
	g.eng.containers = nil
	g.eng.listErr = context.DeadlineExceeded
	if row := g.exposureList(t, id)[0].(map[string]any); row["suspended"] != false {
		t.Fatalf("an unreachable Docker suspended an exposure: %v", row)
	}
}

func TestRemovingASuspendedExposureWithdrawsTheSwitchedRule(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	_, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80})
	eid := out["data"].(map[string]any)["id"].(string)
	g.without("shop-web-1")
	g.exposureList(t, id)
	g.call("DELETE", "/api/tunnel/tunnels/"+id+"/exposures/"+eid+"?env=e1", nil, true)
	if len(g.prov.withdrawn) != 1 || g.prov.withdrawn[0][0] != suspendedService {
		t.Fatalf("the withdrawal must name the rule as it is now (503): %v", g.prov.withdrawn)
	}
}

func TestTheJanitorLoopTicksAndStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var ticks atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		runJanitor(ctx, time.Millisecond, func(context.Context) { ticks.Add(1) })
	}()
	deadline := time.After(2 * time.Second)
	for ticks.Load() < 2 {
		select {
		case <-deadline:
			t.Fatal("the janitor never ticked")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the janitor goroutine outlived its context")
	}
}
