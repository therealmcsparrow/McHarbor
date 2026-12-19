// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

const metricsSample = `# HELP caddy_http_requests_total Counter of HTTP(S) requests made.
# TYPE caddy_http_requests_total counter
caddy_http_requests_total{handler="reverse_proxy",host="shop.example.com",server="srv0"} 120
caddy_http_requests_total{handler="subroute",host="shop.example.com",server="srv0"} 30
caddy_http_requests_total{handler="reverse_proxy",host="blog.example.com:443",server="srv0"} 7
caddy_http_requests_total{handler="reverse_proxy",server="srv0"} 999
caddy_http_request_duration_seconds_count{handler="reverse_proxy",host="shop.example.com"} 5000
go_goroutines 12
`

func TestParseCaddyRequestCountsSumsPerHostAndIgnoresOtherSeries(t *testing.T) {
	got := ParseCaddyRequestCounts(metricsSample)
	if got["shop.example.com"] != 120 {
		t.Errorf("shop = %v, want 120: only the reverse_proxy series counts, the subroute series is the same requests again", got["shop.example.com"])
	}
	if got["blog.example.com"] != 7 {
		t.Errorf("blog = %v, want 7 with the port stripped", got["blog.example.com"])
	}
	if len(got) != 2 {
		t.Errorf("series without a host label or of another metric were counted: %v", got)
	}
}

// scaleEngine is the fake engine plus the two optional surfaces this capability adds.
type scaleEngine struct {
	*fakeEngine
	raw      string
	rawErr   error
	replicas []string
	synced   []string
	syncErr  error
}

func (e *scaleEngine) RawMetrics(context.Context, string) (string, error) { return e.raw, e.rawErr }
func (e *scaleEngine) Replicas(context.Context, string, string, string) ([]string, error) {
	return e.replicas, e.syncErr
}
func (e *scaleEngine) SyncReplicas(_ context.Context, _, project, service, alias string) ([]string, error) {
	e.synced = append(e.synced, project+"/"+service+"="+alias)
	return e.replicas, e.syncErr
}

func scaleRig(t *testing.T) (*rig, *scaleEngine) {
	t.Helper()
	g := newRig(t)
	eng := &scaleEngine{fakeEngine: g.eng}
	g.h.svc.eng = eng
	mux := g.mux.(*chi.Mux)
	mux.Get("/metrics", g.h.HandleMetrics)
	mux.Post("/upstreams", g.h.HandleUpstream)
	return g, eng
}

func TestMetricsReportsRequestsPerHostWithItsTargets(t *testing.T) {
	g, eng := scaleRig(t)
	eng.raw = metricsSample
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "web.shop.svc", "port": 80}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "pathPrefix": "/api", "target": "api", "port": 80}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "idle.example.com", "target": "idle", "port": 80}, true)

	code, out, raw := g.call("GET", "/metrics?env=e1", nil, true)
	if code != http.StatusOK {
		t.Fatalf("metrics: %d %s", code, raw)
	}
	data := out["data"].(map[string]any)
	if data["running"] != true {
		t.Fatalf("running = %v", data["running"])
	}
	hosts := map[string]map[string]any{}
	for _, h := range data["hosts"].([]any) {
		m := h.(map[string]any)
		hosts[m["host"].(string)] = m
	}
	if hosts["shop.example.com"]["requests"] != float64(120) {
		t.Errorf("shop requests = %v", hosts["shop.example.com"]["requests"])
	}
	if ts := hosts["shop.example.com"]["targets"].([]any); len(ts) != 2 {
		t.Errorf("shop targets = %v", ts)
	}
	if hosts["idle.example.com"]["requests"] != float64(0) {
		t.Errorf("a host the proxy never saw must read 0, got %v", hosts["idle.example.com"]["requests"])
	}
	if _, ok := hosts["blog.example.com"]; ok {
		t.Error("a host with no route was reported")
	}
}

func TestMetricsWithoutControllerIsEmptyNotAnError(t *testing.T) {
	g, _ := scaleRig(t)
	code, out, _ := g.call("GET", "/metrics?env=e1", nil, true)
	if code != http.StatusOK || out["data"].(map[string]any)["running"] != false {
		t.Fatalf("got %d %v", code, out)
	}
}

func TestMetricsRequiresAuth(t *testing.T) {
	g, _ := scaleRig(t)
	if code, _, _ := g.call("GET", "/metrics?env=e1", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d", code)
	}
}

func TestMetricsReadFailureIsAnError(t *testing.T) {
	g, eng := scaleRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	eng.rawErr = errors.New("exec failed")
	if code, _, _ := g.call("GET", "/metrics?env=e1", nil, true); code != http.StatusInternalServerError {
		t.Fatalf("got %d", code)
	}
}

func TestSyncUpstreamPointsReplicaRoutesAtTheServiceAlias(t *testing.T) {
	g, eng := scaleRig(t)
	eng.replicas = []string{"shop-web-1", "shop-web-2"}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "shop-web-1", "port": 80}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "other.example.com", "target": "unrelated", "port": 80}, true)

	code, out, raw := g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true)
	if code != http.StatusOK {
		t.Fatalf("sync: %d %s", code, raw)
	}
	data := out["data"].(map[string]any)
	if data["alias"] != "web.shop.svc" || data["replicas"] != float64(2) || data["routes"] != float64(1) {
		t.Fatalf("result = %v", data)
	}
	cfg := g.eng.applies[len(g.eng.applies)-1]
	if !strings.Contains(cfg, "reverse_proxy web.shop.svc:80") || !strings.Contains(cfg, "reverse_proxy unrelated:80") {
		t.Fatalf("config not rewritten for the replica route only:\n%s", cfg)
	}
	// A second sync changes nothing and applies nothing.
	before := len(g.eng.applies)
	g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true)
	if len(g.eng.applies) != before {
		t.Fatal("an idempotent sync reloaded the proxy")
	}
}

func TestSyncUpstreamDoesNotTryToConnectAliasTargets(t *testing.T) {
	g, eng := scaleRig(t)
	eng.replicas = []string{"shop-web-1"}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "shop-web-1", "port": 80}, true)
	g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true)
	g.eng.connected = nil
	if err := g.h.svc.Resync(context.Background(), "e1"); err != nil {
		t.Fatal(err)
	}
	for _, c := range g.eng.connected {
		if isServiceAlias(c) {
			t.Fatalf("a service alias %q was joined to the network as if it were a container", c)
		}
	}
}

func TestSyncUpstreamRestoresRoutesWhenTheConfigIsRejected(t *testing.T) {
	g, eng := scaleRig(t)
	eng.replicas = []string{"shop-web-1"}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "shop-web-1", "port": 80}, true)
	g.eng.applyErr = errors.Join(ErrConfigRejected, errors.New("bad"))
	if code, _, _ := g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true); code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d", code)
	}
	g.eng.applyErr = nil
	_, list, _ := g.call("GET", "/routes?env=e1", nil, true)
	if got := list["data"].([]any)[0].(map[string]any)["target"]; got != "shop-web-1" {
		t.Fatalf("route target = %v, want it restored", got)
	}
}

func TestSyncUpstreamRefusesHostileNamesBeforeTouchingDocker(t *testing.T) {
	g, eng := scaleRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	for _, bad := range []map[string]string{
		{"project": "shop\n}", "service": "web"}, {"project": "shop", "service": "../x"}, {"project": "", "service": "web"},
	} {
		if code, out, _ := g.call("POST", "/upstreams?env=e1", bad, true); code != http.StatusBadRequest || out["code"] != "ingress.invalid_target" {
			t.Errorf("%v: %d %v", bad, code, out)
		}
	}
	if len(eng.synced) != 0 {
		t.Fatalf("docker was reached for a hostile name: %v", eng.synced)
	}
}

func TestSyncUpstreamNeedsAnInstalledController(t *testing.T) {
	g, _ := scaleRig(t)
	if code, out, _ := g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true); code != http.StatusConflict || out["code"] != "ingress.not_installed" {
		t.Fatalf("got %d %v", code, out)
	}
}

func TestMetricsCaddyfileEnablesPerHostMetricsOnlyForACaddyThatKnowsThem(t *testing.T) {
	cfg, err := RenderCaddyfileFor(controllerImage, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, "metrics {\n\t\tper_host\n\t}") {
		t.Fatalf("the global block lacks per-host metrics:\n%s", cfg)
	}
	// A controller installed before the pin runs the floating caddy:2 tag, whose version is unknown:
	// it keeps the Caddyfile it has, because a Caddy older than 2.9 would refuse the whole file.
	old, err := RenderCaddyfileFor("caddy:2", "", nil)
	if err != nil || strings.Contains(old, "metrics") {
		t.Fatalf("an unknown Caddy was given the metrics option: %q, %v", old, err)
	}
}

func TestControllerImageIsPinnedByTagAndDigest(t *testing.T) {
	if !regexp.MustCompile(`^caddy:2\.\d+\.\d+@sha256:[0-9a-f]{64}$`).MatchString(controllerImage) {
		t.Fatalf("controller image %q is not pinned by version tag and digest", controllerImage)
	}
	if !ImageSupportsPerHost(controllerImage) {
		t.Fatalf("the pinned image %q must support per_host metrics (Caddy 2.9.0 or newer)", controllerImage)
	}
}

func TestImageSupportsPerHost(t *testing.T) {
	for image, want := range map[string]bool{
		"caddy:2.10.2": true, "caddy:2.9.0": true, "caddy:v2.9.1@sha256:abc": true, "caddy:3.0.0": true, "docker.io/library/caddy:2.11.9": true,
		"caddy:2.8.4": false, "caddy:2": false, "caddy": false, "caddy:latest": false, "reg:5000/caddy": false, "caddy:2.x": false,
	} {
		if got := ImageSupportsPerHost(image); got != want {
			t.Errorf("ImageSupportsPerHost(%q) = %v, want %v", image, got, want)
		}
	}
}

func TestInstallStoresThePinnedImage(t *testing.T) {
	g, _ := scaleRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	c, err := g.h.svc.st.controller(context.Background(), "e1")
	if err != nil || c == nil || c.Image != controllerImage {
		t.Fatalf("controller = %+v, %v; want the pinned image", c, err)
	}
	if len(g.eng.applies) == 0 {
		// Install renders once; the first reapply must carry the option too.
		g.call("POST", "/routes?env=e1", map[string]any{"host": "a.example.com", "target": "web", "port": 80}, true)
	}
	if !strings.Contains(g.eng.applies[len(g.eng.applies)-1], "per_host") {
		t.Fatal("a controller on the pinned image was applied a Caddyfile without per-host metrics")
	}
}

func TestReapplyReattachesAliasMembersAfterARecreate(t *testing.T) {
	g, eng := scaleRig(t)
	eng.replicas = []string{"shop-web-1", "shop-web-2"}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "shop-web-1", "port": 80}, true)
	g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true)
	eng.synced = nil
	// The replicas were recreated and lost the ingress network; any route change re-joins them.
	if code, _, raw := g.call("POST", "/routes?env=e1", map[string]any{"host": "other.example.com", "target": "unrelated", "port": 80}, true); code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, raw)
	}
	if len(eng.synced) != 1 || eng.synced[0] != "shop/web=web.shop.svc" {
		t.Fatalf("synced = %v, want the alias members attached once on reapply", eng.synced)
	}
	// And the manual reload does too.
	eng.synced = nil
	if err := g.h.svc.Resync(context.Background(), "e1"); err != nil || len(eng.synced) != 1 {
		t.Fatalf("resync: %v, synced %v", err, eng.synced)
	}
}

func TestAliasAttachFailureShowsOnTheRoute(t *testing.T) {
	g, eng := scaleRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	eng.syncErr = errors.New("network gone")
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "web.shop.svc", "port": 80}, true)
	_, list, _ := g.call("GET", "/routes?env=e1", nil, true)
	if got := list["data"].([]any)[0].(map[string]any)["lastError"]; got != "network gone" {
		t.Fatalf("lastError = %v", got)
	}
}

func TestUnparseableAliasTargetShowsAnErrorOnTheRoute(t *testing.T) {
	g, eng := scaleRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	for _, target := range []string{"web.svc", "x.svc"} {
		g.call("POST", "/routes?env=e1", map[string]any{"host": strings.ReplaceAll(target, ".", "-") + ".example.com", "target": target, "port": 80}, true)
	}
	_, list, _ := g.call("GET", "/routes?env=e1", nil, true)
	for _, row := range list["data"].([]any) {
		r := row.(map[string]any)
		if r["lastError"] != ErrInvalidAlias.Error() {
			t.Errorf("route %v: lastError = %q, want the invalid-alias reason", r["target"], r["lastError"])
		}
	}
	if len(eng.synced) != 0 {
		t.Fatalf("an unparseable alias reached docker: %v", eng.synced)
	}
}

func TestReleaseMovesRoutesBackToARunningReplicaAndSurvivesARedeploy(t *testing.T) {
	g, eng := scaleRig(t)
	eng.replicas = []string{"shop-web-1", "shop-web-2"}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "shop-web-1", "port": 80}, true)
	g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true)

	code, out, raw := g.call("POST", "/upstreams?env=e1", map[string]any{"project": "shop", "service": "web", "release": true}, true)
	if code != http.StatusOK || out["data"].(map[string]any)["routes"] != float64(1) {
		t.Fatalf("release: %d %s", code, raw)
	}
	cfg := g.eng.applies[len(g.eng.applies)-1]
	if !strings.Contains(cfg, "reverse_proxy shop-web-1:80") || strings.Contains(cfg, ".svc") {
		t.Fatalf("route not back on a replica:\n%s", cfg)
	}
	// After the release a redeploy needs nothing from the autoscaler: the route names a container
	// the ordinary connect path joins to the network, and no alias member is expected.
	eng.synced, g.eng.connected = nil, nil
	if err := g.h.svc.Resync(context.Background(), "e1"); err != nil {
		t.Fatal(err)
	}
	if len(eng.synced) != 0 || len(g.eng.connected) != 1 || g.eng.connected[0] != "shop-web-1" {
		t.Fatalf("after release: synced %v, connected %v", eng.synced, g.eng.connected)
	}
}

func TestReleaseWithNoRunningReplicaChangesNothing(t *testing.T) {
	g, eng := scaleRig(t)
	eng.replicas = []string{"shop-web-1"}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/routes?env=e1", map[string]any{"host": "shop.example.com", "target": "shop-web-1", "port": 80}, true)
	g.call("POST", "/upstreams?env=e1", map[string]string{"project": "shop", "service": "web"}, true)
	eng.replicas = nil
	before := len(g.eng.applies)
	if code, _, _ := g.call("POST", "/upstreams?env=e1", map[string]any{"project": "shop", "service": "web", "release": true}, true); code != http.StatusOK {
		t.Fatalf("got %d", code)
	}
	_, list, _ := g.call("GET", "/routes?env=e1", nil, true)
	if got := list["data"].([]any)[0].(map[string]any)["target"]; got != "web.shop.svc" || len(g.eng.applies) != before {
		t.Fatalf("target %v, applies %d -> %d: with nothing to point at the route must stay", got, before, len(g.eng.applies))
	}
}

func TestSplitAlias(t *testing.T) {
	for alias, want := range map[string][3]string{
		"web.shop.svc": {"shop", "web", "ok"}, "my.svc.shop.svc": {"shop", "my.svc", "ok"},
		"web.svc": {"", "", ""}, "shop-web-1": {"", "", ""}, ".shop.svc": {"", "", ""},
	} {
		p, s, ok := splitAlias(alias)
		if (want[2] == "ok") != ok || p != want[0] || s != want[1] {
			t.Errorf("splitAlias(%q) = %q %q %v", alias, p, s, ok)
		}
	}
}
