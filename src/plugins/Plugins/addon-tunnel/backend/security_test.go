// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func stackCfCreate() map[string]any {
	body := cfCreate()
	body["name"], body["placement"], body["stack"] = "shopedge", "stack", "shop"
	return body
}

func (g *rig) expose(id string, body map[string]any) (int, map[string]any) {
	code, out, _ := g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", body, true)
	return code, out
}

func TestAnEnvironmentTunnelRefusesAnythingThatIsNotAContainerOfTheEnvironment(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	for _, target := range []string{
		"10.0.0.5", "192.168.1.20", "127.0.0.1", "localhost", "host.docker.internal", "Host.Docker.Internal",
		"printer.lan", "nas", "nonexistent", "mcharbor-tunnel-abcdef012345",
	} {
		code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": target, "port": 80})
		if code != http.StatusBadRequest || out["code"] != "tunnel.invalid_target" {
			t.Errorf("target %q: %d %v", target, code, out["code"])
		}
	}
	if len(g.prov.exposed) != 0 || len(g.eng.connected) != 0 {
		t.Fatalf("a refused target still reached the provider or the network: %v %v", g.prov.exposed, g.eng.connected)
	}
}

func TestAStackTunnelOnlyPublishesContainersOfItsOwnStack(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	for _, target := range []string{"db", "other-db-1", "extra-container", "10.1.2.3", "host.docker.internal"} {
		code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": target, "port": 80})
		if code != http.StatusBadRequest || out["code"] != "tunnel.invalid_target" {
			t.Errorf("target %q: %d %v", target, code, out["code"])
		}
	}
	if len(g.prov.exposed) != 0 {
		t.Fatalf("a foreign container was published: %v", g.prov.exposed)
	}
	// The service name and the full container name both resolve, and the connector dials the service name.
	for _, target := range []string{"web", "shop-web-1"} {
		g.prov.exposed = map[string]string{}
		code, out := g.expose(id, map[string]any{"hostname": "app" + fmt.Sprint(len(target)) + ".example.com", "target": target, "port": 80})
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", target, code, out)
		}
		for _, svc := range g.prov.exposed {
			if svc != "http://web:80" {
				t.Errorf("%s dialled %s", target, svc)
			}
		}
	}
}

func TestAStackContainerOffTheConnectorsNetworkIsRefused(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	stray := composeContainer("shop", "worker", 9000)
	stray.Networks = []string{"shop_internal"}
	g.eng.containers = append(g.eng.containers, stray)
	if code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "worker", "port": 9000}); code != http.StatusBadRequest {
		t.Fatalf("a container the connector cannot reach was accepted: %d %v", code, out)
	}
}

func TestTargetsListsWhatTheTunnelMayPublishWithItsPorts(t *testing.T) {
	g := newRig(t)
	stack := g.create(t, stackCfCreate())
	_, out, raw := g.call("GET", "/api/tunnel/tunnels/"+stack+"/targets?env=e1", nil, true)
	if strings.Contains(raw, `"db"`) || strings.Contains(raw, "mcharbor-tunnel-") || strings.Contains(raw, "other") {
		t.Fatalf("targets leak containers outside the stack: %s", raw)
	}
	list := out["data"].([]any)
	if len(list) != 4 || list[3].(map[string]any)["name"] != "web" || list[3].(map[string]any)["container"] != "shop-web-1" {
		t.Fatalf("targets = %v", list)
	}
	envID := g.create(t, cfCreate())
	_, _, raw = g.call("GET", "/api/tunnel/tunnels/"+envID+"/targets?env=e1", nil, true)
	if strings.Contains(raw, "mcharbor-tunnel-") || !strings.Contains(raw, `"name":"db"`) {
		t.Fatalf("environment targets = %s", raw)
	}
}

func TestAttachingAContainerToTheTunnelNetworkNeedsContainersManage(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	g.rbac.manage = false
	code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 8080})
	if code != http.StatusForbidden || out["code"] != "tunnel.container_permission_required" {
		t.Fatalf("got %d %v", code, out)
	}
	if len(g.eng.connected) != 0 || len(g.prov.exposed) != 0 {
		t.Fatal("the container was attached or published without the permission")
	}
	if code, _, _ := g.call("GET", "/api/tunnel/tunnels/"+id+"/targets?env=e1", nil, true); code != http.StatusForbidden {
		t.Fatalf("listing environment containers without containers.manage: %d", code)
	}
}

func TestAStackTunnelAttachesNothingSoItNeedsNoContainerPermission(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	g.rbac.manage = false
	if code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80}); code != http.StatusCreated {
		t.Fatalf("got %d %v", code, out)
	}
	if len(g.eng.connected) != 0 {
		t.Fatalf("a stack sidecar attached containers: %v", g.eng.connected)
	}
}

func TestFunnelNeedsTheSecondConfirmation(t *testing.T) {
	g := newRig(t)
	id := g.create(t, tsCreate())
	body := map[string]any{"hostname": "shop.tail1234.ts.net", "target": "web", "port": 80, "funnel": true}
	code, out := g.expose(id, body)
	if code != http.StatusBadRequest || out["code"] != "tunnel.confirm_funnel_required" {
		t.Fatalf("got %d %v", code, out)
	}
	if len(g.eng.files) != 0 {
		t.Fatal("the serve configuration was written before the funnel was confirmed")
	}
	body["confirmFunnel"] = true
	if code, out := g.expose(id, body); code != http.StatusCreated {
		t.Fatalf("confirmed: %d %v", code, out)
	}
	cf := g.create(t, stackCfCreate())
	body["hostname"] = "app.example.com"
	if code, out := g.expose(cf, body); code != http.StatusBadRequest || out["code"] != "tunnel.invalid_config" {
		t.Fatalf("funnel on cloudflare: %d %v", code, out)
	}
}

func TestExposureAuditRecordsTargetPortHostnameAndFunnel(t *testing.T) {
	g := newRig(t)
	id := g.create(t, tsCreate())
	g.expose(id, map[string]any{"hostname": "shop.tail1234.ts.net", "target": "web", "port": 80, "funnel": true, "confirmFunnel": true})
	var row map[string]any
	for _, e := range g.audit.events {
		if e["event"] == "plugin.tunnel.exposure.created" {
			row = e
		}
	}
	if row == nil {
		t.Fatalf("no exposure audit row in %v", g.audit.events)
	}
	if row["hostname"] != "shop.tail1234.ts.net" || row["target"] != "web" || row["port"] != 80 || row["funnel"] != true {
		t.Fatalf("audit row = %v", row)
	}
	for _, v := range row {
		if s, ok := v.(string); ok && strings.Contains(s, "tskey-") {
			t.Fatalf("a secret reached the audit row: %v", row)
		}
	}
}

func TestACloudflareExposureRemembersItsRecordAndWithdrawsItWithTheSameMarker(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	_, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 8080})
	eid := out["data"].(map[string]any)["id"].(string)
	if len(g.prov.markers) != 1 || g.prov.markers[0] != dnsMarkerPrefix+eid {
		t.Fatalf("markers = %v for exposure %s", g.prov.markers, eid)
	}
	if code, _, _ := g.call("DELETE", "/api/tunnel/tunnels/"+id+"/exposures/"+eid+"?env=e1", nil, true); code != http.StatusOK {
		t.Fatalf("unexpose: %d", code)
	}
	want := [3]string{"http://web:8080", "rec-app.example.com", dnsMarkerPrefix + eid}
	if len(g.prov.withdrawn) != 1 || g.prov.withdrawn[0] != want {
		t.Fatalf("withdrawn = %v, want %v", g.prov.withdrawn, want)
	}
}

func TestAForeignRuleOrRecordIsAConflictAndStoresNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		code string
	}{
		"rule":   {ErrForeignRule, "tunnel.foreign_rule"},
		"record": {ErrForeignDNS, "tunnel.foreign_dns"},
	} {
		g := newRig(t)
		id := g.create(t, cfCreate())
		g.prov.exposeErr = fmt.Errorf("%w: app.example.com", tc.err)
		code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80})
		if code != http.StatusConflict || out["code"] != tc.code {
			t.Fatalf("%s: %d %v", name, code, out)
		}
		_, _, raw := g.call("GET", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", nil, true)
		if strings.Contains(raw, "app.example.com") {
			t.Fatalf("%s: an exposure was stored for a hostname that was refused: %s", name, raw)
		}
	}
}

// labelled is a stack container whose compose service label says whatever the stack's author wrote.
func labelled(name, service string, ports ...int) containerInfo {
	c := composeContainer("shop", name, ports...)
	c.Labels[composeServiceLabel] = service
	return c
}

func TestADialNameIsNeverTakenFromAnUnvalidatedServiceLabel(t *testing.T) {
	for label, container := range map[string]string{
		"192.168.1.10": "shop-evil1-1", "localhost": "shop-evil2-1", "host.docker.internal": "shop-evil3-1",
		"printer.lan:9100": "shop-evil4-1", "10.0.0.1": "shop-evil5-1",
	} {
		// Each label gets its own rig so one refusal cannot mask another.
		g := newRig(t)
		id := g.create(t, stackCfCreate())
		c := labelled(strings.TrimSuffix(strings.TrimPrefix(container, "shop-"), "-1"), label, 80)
		g.eng.containers = append(g.eng.containers, c)

		code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": label, "port": 80})
		if code != http.StatusBadRequest || out["code"] != "tunnel.invalid_target" || len(g.prov.exposed) != 0 {
			t.Errorf("label %q was accepted as a target: %d %v %v", label, code, out["code"], g.prov.exposed)
		}
		if code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": container, "port": 80}); code != http.StatusCreated {
			t.Fatalf("container %s by its own name: %d %v", container, code, out)
		}
		if got := g.prov.exposed["app.example.com"]; got != "http://"+container+":80" {
			t.Errorf("label %q: the connector dials %q, want the container's own name", label, got)
		}
	}
}

func TestAnOrdinaryForgedLabelWithoutADockerAliasIsNeverDialled(t *testing.T) {
	stack := Tunnel{Placement: PlacementStack, Stack: "shop"}
	for _, label := range []string{"nas.lan", "printer", "db.internal", "fileserver", "router.home.arpa"} {
		c := labelled("evil", label, 80) // Docker reports only "evil" and the short id as its names
		got := targetsFor(stack, []containerInfo{c})
		if len(got) != 1 || got[0].Name != "shop-evil-1" {
			t.Errorf("label %q: dial name = %+v, want the container's own name", label, got)
		}

		g := newRig(t)
		id := g.create(t, stackCfCreate())
		g.eng.containers = append(g.eng.containers, c)
		if code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": label, "port": 80}); code != http.StatusBadRequest {
			t.Errorf("label %q was accepted as a target: %d %v", label, code, out)
		}
		if code, _ := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "shop-evil-1", "port": 80}); code != http.StatusCreated {
			t.Fatalf("label %q: container by its own name: %d", label, code)
		}
		if got := g.prov.exposed["app.example.com"]; got != "http://shop-evil-1:80" {
			t.Errorf("label %q: the connector dials %q", label, got)
		}
	}
}

func TestADockerReportedAliasWithoutADotIsDialled(t *testing.T) {
	stack := Tunnel{Placement: PlacementStack, Stack: "shop"}
	c := labelled("evil", "printer", 80)
	c.Aliases["shop_default"] = append(c.Aliases["shop_default"], "printer")
	if got := targetsFor(stack, []containerInfo{c}); len(got) != 1 || got[0].Name != "printer" || got[0].Container != "shop-evil-1" {
		t.Fatalf("a real alias should be dialled: %+v", got)
	}
	// An alias on some other network says nothing about the connector's network.
	c.Aliases = map[string][]string{"shop_backend": {"printer"}}
	if got := targetsFor(stack, []containerInfo{c}); got[0].Name != "shop-evil-1" {
		t.Fatalf("an alias from another network was trusted: %+v", got)
	}
}

func TestADottedNameIsNeverDialledEvenWhenDockerReportsItAsAnAlias(t *testing.T) {
	stack := Tunnel{Placement: PlacementStack, Stack: "shop"}
	for _, label := range []string{"nas.lan", "db.internal"} {
		c := labelled("evil", label, 80)
		c.Aliases["shop_default"] = append(c.Aliases["shop_default"], label)
		if got := targetsFor(stack, []containerInfo{c}); len(got) != 1 || got[0].Name != "shop-evil-1" {
			t.Errorf("%q: dial name = %+v", label, got)
		}
	}
}

func TestAnAliasAnotherContainerAlsoReportsIsNotDialled(t *testing.T) {
	stack := Tunnel{Placement: PlacementStack, Stack: "shop"}
	c := labelled("evil", "cache", 80)
	c.Aliases["shop_default"] = append(c.Aliases["shop_default"], "cache")
	thief := plain("sidecar")
	thief.Networks = []string{"shop_default"}
	thief.Aliases = map[string][]string{"shop_default": {"cache"}}
	for _, got := range targetsFor(stack, []containerInfo{c}) {
		if got.Name != "cache" {
			t.Fatalf("alone, the alias is fine: %+v", got)
		}
	}
	for _, got := range targetsFor(stack, []containerInfo{c, thief}) {
		if got.Container == "shop-evil-1" && got.Name != "shop-evil-1" {
			t.Fatalf("a contested alias was dialled: %+v", got)
		}
	}
}

func TestReleasingAnUnknownHostnameWritesNoAuditRow(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	if code, _, _ := g.call("DELETE", "/api/tunnel/hostnames?env=e1&hostname=nobody.example.com", nil, true); code != http.StatusOK {
		t.Fatalf("release: %d", code)
	}
	g.expose(id, map[string]any{"hostname": "keep.example.com", "target": "web", "port": 80})
	g.call("DELETE", "/api/tunnel/hostnames?env=e1&hostname=keep.example.com", nil, true) // made by hand, not released
	for _, e := range g.audit.events {
		if e["event"] == "plugin.tunnel.hostname.released" {
			t.Fatalf("an audit row for a release that withdrew nothing: %v", e)
		}
	}
	req := map[string]any{"hostname": "pr-9.example.com", "upstream": map[string]any{"target": "api", "port": 80}}
	g.call("POST", "/api/tunnel/hostnames?env=e1", req, true)
	g.call("DELETE", "/api/tunnel/hostnames?env=e1&hostname=pr-9.example.com", nil, true)
	var row map[string]any
	for _, e := range g.audit.events {
		if e["event"] == "plugin.tunnel.hostname.released" {
			row = e
		}
	}
	if row == nil || row["target"] != "api" || row["port"] != 80 || row["stack"] != "shop" {
		t.Fatalf("release row = %v", row)
	}
}

func TestEveryProviderPathDialsOnlyTheSafeName(t *testing.T) {
	g := newRig(t)
	bad := labelled("evil", "192.168.1.10", 80)
	g.eng.containers = append(g.eng.containers, bad)

	ts := tsCreate()
	ts["name"] = "shoptail"
	id := g.create(t, ts)
	if code, _ := g.expose(id, map[string]any{"hostname": "shop.tail1234.ts.net", "target": "shop-evil-1", "port": 80}); code != http.StatusCreated {
		t.Fatalf("tailscale expose by container name: %d", code)
	}
	if serve := string(g.eng.files[len(g.eng.files)-1].Body); strings.Contains(serve, "192.168.1.10") || !strings.Contains(serve, "http://shop-evil-1:80") {
		t.Fatalf("serve config = %s", serve)
	}

	g.create(t, stackCfCreate())
	req := map[string]any{"hostname": "pr-1.example.com", "upstream": map[string]any{"target": "192.168.1.10", "port": 80}}
	if code, out, _ := g.call("POST", "/api/tunnel/hostnames?env=e1", req, true); code != http.StatusBadRequest || out["code"] != "tunnel.invalid_target" {
		t.Fatalf("hostname provider accepted a label: %d %v", code, out)
	}
	if len(g.prov.exposed) != 0 {
		t.Fatalf("the provider was reached: %v", g.prov.exposed)
	}
}

func TestAContainerNamedLikeAnAddressIsNotOffered(t *testing.T) {
	stack := Tunnel{Placement: PlacementStack, Stack: "shop"}
	c := composeContainer("shop", "odd")
	c.Names = []string{"/192.168.1.10"}
	c.Labels[composeServiceLabel] = "localhost"
	if got := targetsFor(stack, []containerInfo{c}); len(got) != 0 {
		t.Fatalf("offered %+v", got)
	}
	env := Tunnel{Placement: PlacementEnvironment}
	if got := targetsFor(env, []containerInfo{plain("192.168.1.10")}); len(got) != 0 {
		t.Fatalf("an environment tunnel offered %+v", got)
	}
}

func TestAServiceAliasAnotherContainerAlsoAnswersToIsNotUsed(t *testing.T) {
	stack := Tunnel{Placement: PlacementStack, Stack: "shop"}
	worker := composeContainer("shop", "worker", 9000)
	outsider := plain("worker")
	outsider.Networks = []string{"shop_default"}
	rival := composeContainer("other", "worker")
	rival.Networks = []string{"shop_default"}
	for name, all := range map[string][]containerInfo{
		"a container named like the service": {worker, outsider},
		"another project's service":          {worker, rival},
	} {
		got := targetsFor(stack, all)
		if len(got) != 1 || got[0].Name != "shop-worker-1" {
			t.Errorf("%s: dial name = %+v, want the container's own name", name, got)
		}
	}
	if got := targetsFor(stack, []containerInfo{worker}); len(got) != 1 || got[0].Name != "worker" {
		t.Errorf("an unambiguous alias should be used: %+v", got)
	}
}

func TestAContainerOfAnotherProjectOnTheStacksNetworkIsNotATarget(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	spy := composeContainer("other", "spy", 80)
	spy.Networks = []string{"shop_default"}
	g.eng.containers = append(g.eng.containers, spy)
	for _, target := range []string{"spy", "other-spy-1"} {
		if code, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": target, "port": 80}); code != http.StatusBadRequest {
			t.Errorf("%s: a container of another project was accepted: %d %v", target, code, out)
		}
	}
	if got := targetsFor(Tunnel{Placement: PlacementStack, Stack: "shop"}, g.eng.containers); len(got) != 4 {
		t.Fatalf("targets = %+v", got)
	}
}

func TestCreatingAConnectorNeedsContainersManage(t *testing.T) {
	for name, body := range map[string]map[string]any{"environment": cfCreate(), "stack": stackCfCreate()} {
		g := newRig(t)
		g.rbac.manage = false
		code, out, _ := g.call("POST", "/api/tunnel/tunnels?env=e1", body, true)
		if code != http.StatusForbidden || out["code"] != "tunnel.container_permission_required" {
			t.Errorf("%s: %d %v", name, code, out)
		}
		if len(g.eng.deployed) != 0 {
			t.Errorf("%s: a connector was started without the permission", name)
		}
	}
}

func TestRemovalAuditRowsNameTheHostnameTargetAndStack(t *testing.T) {
	g := newRig(t)
	id := g.create(t, stackCfCreate())
	_, out := g.expose(id, map[string]any{"hostname": "app.example.com", "target": "web", "port": 80})
	eid := out["data"].(map[string]any)["id"].(string)
	g.call("DELETE", "/api/tunnel/tunnels/"+id+"/exposures/"+eid+"?env=e1", nil, true)
	g.expose(id, map[string]any{"hostname": "b.example.com", "target": "api", "port": 80})
	g.call("DELETE", "/api/tunnel/tunnels/"+id+"?env=e1&force=true", nil, true)

	rows := map[string]map[string]any{}
	for _, e := range g.audit.events {
		rows[e["event"].(string)] = e
	}
	un := rows["plugin.tunnel.exposure.removed"]
	if un["hostname"] != "app.example.com" || un["target"] != "web" || un["port"] != 80 || un["stack"] != "shop" {
		t.Fatalf("exposure removal row = %v", un)
	}
	rm := rows["plugin.tunnel.tunnel.removed"]
	hosts, _ := rm["hostnames"].([]string)
	if rm["stack"] != "shop" || rm["tunnel_name"] != "shopedge" || len(hosts) != 1 || hosts[0] != "b.example.com" || rm["force"] != true {
		t.Fatalf("tunnel removal row = %v", rm)
	}
	per, _ := rm["exposures"].([]map[string]any)
	if len(per) != 1 || per[0]["hostname"] != "b.example.com" || per[0]["target"] != "api" || per[0]["port"] != 80 {
		t.Fatalf("the removal row must list target and port per hostname: %v", rm["exposures"])
	}
}

func TestMatchTargetResolvesServiceAndContainerNames(t *testing.T) {
	stack := Tunnel{Placement: PlacementStack, Stack: "shop"}
	all := defaultContainers()
	got, err := matchTarget(stack, all, "shop-api-1")
	if err != nil || got.Name != "api" || got.Container != "shop-api-1" {
		t.Fatalf("got %+v %v", got, err)
	}
	env := Tunnel{Placement: PlacementEnvironment}
	if got, err := matchTarget(env, all, "db"); err != nil || got.Name != "db" {
		t.Fatalf("environment tunnel: %+v %v", got, err)
	}
	if _, err := matchTarget(env, all, "mcharbor-tunnel-abcdef012345"); err == nil {
		t.Fatal("a connector container was offered as a target")
	}
}
