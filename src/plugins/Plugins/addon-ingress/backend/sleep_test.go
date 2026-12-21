// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

const testWakeToken = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJ0123456"

// projectEngine is the fake engine with the compose project of each container, which is what tells the
// plugin which routes front a stack.
type projectFake struct {
	*fakeEngine
	projects   map[string]string
	wakeJoined []string
	up         map[string]bool
	probed     []string
	probeErr   error
	members    []WakeEndpoint
}

func TestMembersListsTheWakeNetworkAsDockerReportsItNow(t *testing.T) {
	g, pf := sleepRig(t)
	pf.members = []WakeEndpoint{{ContainerID: "c1", IP: "172.30.0.2", Name: "mcharbor-ingress"}, {ContainerID: "c2", IP: "172.30.0.3", Name: "mcharbor"}}
	res, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Members: true})
	if err != nil || len(res.Wake) != 2 || res.Wake[1].IP != "172.30.0.3" {
		t.Fatalf("members = %+v, %v", res, err)
	}
}

func TestAProjectThatJoinedTheWakeNetworkIsNotParked(t *testing.T) {
	g, pf := sleepRig(t)
	pf.members = []WakeEndpoint{{ContainerID: "c9", IP: "172.30.0.9", Name: "shop-web-1", Project: "shop"}}
	before := len(g.eng.applies)
	_, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken})
	if !errors.Is(err, ErrWakeNetworkJoined) || len(g.eng.applies) != before {
		t.Fatalf("err = %v, applies %d -> %d", err, before, len(g.eng.applies))
	}
}

func TestOnlyAMissingNcMeansTheControllerCannotProbe(t *testing.T) {
	if _, err := probeStartOutcome(errors.New(`OCI runtime exec failed: exec: "nc": executable file not found in $PATH`)); !errors.Is(err, ErrProbeUnsupported) {
		t.Fatalf("missing nc: %v", err)
	}
	for _, msg := range []string{"container is restarting", "context deadline exceeded", "permission denied"} {
		if up, err := probeStartOutcome(errors.New(msg)); up || err != nil {
			t.Errorf("%q: up=%v err=%v, want not ready and retried", msg, up, err)
		}
	}
	cases := map[int]struct {
		up          bool
		unsupported bool
	}{0: {true, false}, 1: {false, false}, 126: {false, false}, 127: {false, true}}
	for code, want := range cases {
		up, err := probeExitOutcome(code)
		if up != want.up || errors.Is(err, ErrProbeUnsupported) != want.unsupported {
			t.Errorf("exit %d: up=%v err=%v", code, up, err)
		}
	}
}

func (p *projectFake) ContainerProjects(context.Context, string) (map[string]string, error) {
	return p.projects, nil
}

func (p *projectFake) JoinWakeNetwork(_ context.Context, _, container string) (WakeEndpoint, error) {
	p.wakeJoined = append(p.wakeJoined, container)
	return WakeEndpoint{ContainerID: "abc123full", IP: "172.30.0.3"}, nil
}

func (p *projectFake) WakeMembers(context.Context, string) ([]WakeEndpoint, error) {
	return p.members, nil
}

func (p *projectFake) ProbeTarget(_ context.Context, _, host string, port int) (bool, error) {
	addr := host + ":" + strconv.Itoa(port)
	p.probed = append(p.probed, addr)
	if p.probeErr != nil {
		return false, p.probeErr
	}
	return p.up[addr], nil
}

func sleepRig(t *testing.T) (*rig, *projectFake) {
	t.Helper()
	g := newRig(t)
	pf := &projectFake{fakeEngine: g.eng, projects: map[string]string{"shop-web-1": "shop", "blog-app-1": "blog", "mcharbor": "harbor"}}
	g.h.svc.eng = pf
	ctx := context.Background()
	if err := g.h.svc.Install(ctx, "env1", ""); err != nil {
		t.Fatal(err)
	}
	for _, in := range []RouteInput{
		{Host: "shop.example.com", Target: "shop-web-1", Port: 80},
		{Host: "api.shop.example.com", Target: "web.shop.svc", Port: 8080},
		{Host: "blog.example.com", Target: "blog-app-1", Port: 80},
	} {
		if _, err := g.h.svc.CreateRoute(ctx, "env1", in); err != nil {
			t.Fatalf("create %s: %v", in.Host, err)
		}
	}
	return g, pf
}

func lastConfig(t *testing.T, g *rig) string {
	t.Helper()
	if len(g.eng.applies) == 0 {
		t.Fatal("no config was applied")
	}
	return g.eng.applies[len(g.eng.applies)-1]
}

// hostBlock returns the part of a Caddyfile that serves host.
func hostBlock(cfg, host string) string {
	i := strings.Index(cfg, "https://"+host+" {")
	if i < 0 {
		i = strings.Index(cfg, "\n"+host+" {")
	}
	if i < 0 {
		return ""
	}
	rest := cfg[i:]
	if j := strings.Index(rest, "\n}\n"); j >= 0 {
		return rest[:j]
	}
	return rest
}

func TestSleepParksOnlyTheProjectsRoutesBehindTheWakeHandler(t *testing.T) {
	g, _ := sleepRig(t)
	res, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken})
	if err != nil {
		t.Fatalf("Sleep: %v", err)
	}
	if res.Routes != 2 {
		t.Fatalf("parked %d routes, want the 2 that front shop", res.Routes)
	}
	cfg := lastConfig(t, g)
	for _, host := range []string{"shop.example.com", "api.shop.example.com"} {
		block := hostBlock(cfg, host)
		for _, want := range []string{"forward_auth http://mcharbor:8705 {", "uri /api/stack-wake", "header_up X-McHarbor-Wake {file./etc/caddy/wake/",
			"header_up -Cookie", "header_up -Authorization"} {
			if !strings.Contains(block, want) {
				t.Errorf("%s block lacks %q:\n%s", host, want, block)
			}
		}
		// The upstream stays the real one, so a request the wake handler lets through reaches the stack.
		if strings.Index(block, "forward_auth") > strings.Index(block, "reverse_proxy") {
			t.Errorf("%s: forward_auth must come before reverse_proxy:\n%s", host, block)
		}
	}
	if strings.Contains(hostBlock(cfg, "blog.example.com"), "forward_auth") {
		t.Error("a route of another stack was parked")
	}
}

func TestTheWakeHostJoinsOnlyTheWakeNetworkNeverTheIngressNetwork(t *testing.T) {
	g, pf := sleepRig(t)
	g.eng.ids = map[string]string{"mcharbor": "abc123"}
	g.eng.connected = nil
	res, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken})
	if err != nil {
		t.Fatal(err)
	}
	if containsString(g.eng.connected, "mcharbor") {
		t.Fatalf("the wake host joined the ingress network, which every routed workload shares: %v", g.eng.connected)
	}
	if !containsString(pf.wakeJoined, "mcharbor") {
		t.Fatalf("wake network joins = %v, want mcharbor", pf.wakeJoined)
	}
	if len(res.Wake) != 1 || res.Wake[0].IP != "172.30.0.3" || res.Wake[0].ContainerID != "abc123full" {
		t.Fatalf("wake endpoints = %+v", res.Wake)
	}
}

func TestAWakeHostThatIsNoContainerJoinsNothing(t *testing.T) {
	g, pf := sleepRig(t)
	g.eng.ids = map[string]string{}
	if _, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: "https://harbor.example.com/api/stack-wake", Token: testWakeToken}); err != nil {
		t.Fatal(err)
	}
	if len(pf.wakeJoined) != 0 {
		t.Fatalf("a DNS name was treated as a container: %v", pf.wakeJoined)
	}
}

func TestProbeReportsPendingTargetsUntilTheyAnswer(t *testing.T) {
	g, pf := sleepRig(t)
	ctx := context.Background()
	if _, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken}); err != nil {
		t.Fatal(err)
	}
	applies := len(g.eng.applies)
	pf.up = map[string]bool{"shop-web-1:80": true}
	res, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", Probe: true})
	if err != nil || res.Ready || len(res.Pending) != 1 || res.Pending[0] != "web.shop.svc:8080" {
		t.Fatalf("probe = %+v, %v; want web.shop.svc:8080 pending", res, err)
	}
	pf.up["web.shop.svc:8080"] = true
	if res, err = g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", Probe: true}); err != nil || !res.Ready {
		t.Fatalf("probe = %+v, %v; want ready", res, err)
	}
	if len(g.eng.applies) != applies {
		t.Fatal("a probe reloaded the proxy")
	}
	for _, p := range pf.probed {
		if strings.HasPrefix(p, "blog") {
			t.Fatalf("a route of another stack was probed: %v", pf.probed)
		}
	}
}

func TestAControllerThatCannotProbeLeavesReadinessToTheHost(t *testing.T) {
	g, pf := sleepRig(t)
	ctx := context.Background()
	if _, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken}); err != nil {
		t.Fatal(err)
	}
	pf.probeErr = ErrProbeUnsupported
	if res, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", Probe: true}); err != nil || !res.Ready || !res.Unsupported {
		t.Fatalf("probe = %+v, %v; want ready", res, err)
	}
}

func TestReleaseGivesTheRoutesBackAndIsIdempotent(t *testing.T) {
	g, _ := sleepRig(t)
	ctx := context.Background()
	if _, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", WakeURL: "https://harbor.lan/api/stack-wake", Token: testWakeToken}); err != nil {
		t.Fatal(err)
	}
	res, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", Release: true})
	if err != nil || res.Routes != 2 {
		t.Fatalf("release = %+v, %v", res, err)
	}
	if cfg := lastConfig(t, g); strings.Contains(cfg, "forward_auth") || strings.Contains(cfg, testWakeToken) {
		t.Fatalf("the released config still parks a route:\n%s", cfg)
	}
	again, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", Release: true})
	if err != nil || again.Routes != 0 {
		t.Fatalf("second release = %+v, %v", again, err)
	}
}

func TestSleepRefusesAProjectNoRouteFronts(t *testing.T) {
	g, _ := sleepRig(t)
	before := len(g.eng.applies)
	_, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "wiki", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken})
	if !errors.Is(err, ErrNoSleepRoutes) {
		t.Fatalf("err = %v, want ErrNoSleepRoutes", err)
	}
	if len(g.eng.applies) != before {
		t.Fatal("a refused park reloaded the proxy")
	}
}

func TestSleepRefusesAWakeAddressThatCouldInjectConfig(t *testing.T) {
	g, _ := sleepRig(t)
	before := len(g.eng.applies)
	for _, bad := range []string{
		"", "mcharbor:8705/api/stack-wake", "ftp://mcharbor/api/stack-wake", "http://mcharbor:8705",
		"http://user:pw@mcharbor:8705/api/stack-wake", "http://mcharbor:8705/api/stack-wake?x=1",
		"http://mcharbor:8705/api/stack-wake#f", "http://mc harbor:8705/api/stack-wake",
		"http://mcharbor:8705/api/stack-wake\n}\nevil.example.com {", "http://mcharbor:99999/api/stack-wake",
		"http://mcharbor:8705/api/../admin", "http://{mcharbor}/api/stack-wake",
	} {
		_, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: bad, Token: testWakeToken})
		if !errors.Is(err, ErrInvalidWake) {
			t.Errorf("wake URL %q: err = %v, want ErrInvalidWake", bad, err)
		}
	}
	for _, bad := range []string{"", "short", testWakeToken + " x", "abc{def}ghijklmnopqrstuvwxyz0123456789"} {
		_, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: bad})
		if !errors.Is(err, ErrInvalidWake) {
			t.Errorf("token %q: err = %v, want ErrInvalidWake", bad, err)
		}
	}
	if len(g.eng.applies) != before {
		t.Fatal("a refused wake address reached the proxy")
	}
}

func TestSleepRestoresTheRoutesWhenTheProxyRejectsTheConfig(t *testing.T) {
	g, _ := sleepRig(t)
	g.eng.applyErr = ErrConfigRejected
	if _, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken}); !errors.Is(err, ErrConfigRejected) {
		t.Fatalf("err = %v", err)
	}
	routes, err := g.h.svc.st.routes(context.Background(), "env1")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range routes {
		if r.SleepProject != "" || r.WakeToken != "" {
			t.Fatalf("route %s stayed parked after a rejected config", r.Host)
		}
	}
}

func TestEditingAParkedRouteKeepsItParked(t *testing.T) {
	g, _ := sleepRig(t)
	ctx := context.Background()
	if _, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken}); err != nil {
		t.Fatal(err)
	}
	routes, err := g.h.svc.st.routes(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, r := range routes {
		if r.Host == "shop.example.com" {
			id = r.ID
		}
	}
	if _, err := g.h.svc.UpdateRoute(ctx, "env1", id, RouteInput{Host: "shop.example.com", Target: "shop-web-1", Port: 81}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hostBlock(lastConfig(t, g), "shop.example.com"), "forward_auth") {
		t.Fatal("editing a parked route dropped its wake handler")
	}
}

func TestRouteListNeverCarriesTheWakeToken(t *testing.T) {
	g, _ := sleepRig(t)
	if _, err := g.h.svc.Sleep(context.Background(), "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken}); err != nil {
		t.Fatal(err)
	}
	code, _, body := g.call(http.MethodGet, "/routes?env=env1", nil, true)
	if code != http.StatusOK || strings.Contains(body, testWakeToken) || !strings.Contains(body, `"sleeping":true`) {
		t.Fatalf("route list (%d): %s", code, body)
	}
}

func TestMetricsNameTheComposeProjectsEachHostFronts(t *testing.T) {
	g, _ := sleepRig(t)
	m, err := g.h.svc.hostProjects(context.Background(), "env1", []HostMetric{
		{Host: "shop.example.com", Targets: []string{"shop-web-1"}},
		{Host: "api.shop.example.com", Targets: []string{"web.shop.svc"}},
		{Host: "blog.example.com", Targets: []string{"blog-app-1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"shop.example.com": "shop", "api.shop.example.com": "shop", "blog.example.com": "blog"}
	for _, h := range m {
		if len(h.Projects) != 1 || h.Projects[0] != want[h.Host] {
			t.Errorf("%s projects = %v, want [%s]", h.Host, h.Projects, want[h.Host])
		}
	}
}
