// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

type auditRecord struct {
	event  string
	fields map[string]any
}

type fakeAudit struct{ events []auditRecord }

func (a *fakeAudit) Emit(event string, fields map[string]any) error {
	a.events = append(a.events, auditRecord{event, fields})
	return nil
}

func (a *fakeAudit) find(event string) (auditRecord, bool) {
	for i := len(a.events) - 1; i >= 0; i-- {
		if a.events[i].event == event {
			return a.events[i], true
		}
	}
	return auditRecord{}, false
}

// wafRig is an installed controller on the stock image with one route, a pinned WAF image and an
// engine that records which image every install used.
func wafRig(t *testing.T) (*rig, *upgradeEngine, *fakeAudit, string) {
	t.Helper()
	upgradeSettle = 0
	prev := pinnedCaddyWAFImage
	pinnedCaddyWAFImage = testWAFImage
	t.Cleanup(func() { pinnedCaddyWAFImage = prev })
	g := newRig(t)
	eng := &upgradeEngine{fakeEngine: g.eng, configSeen: map[string]string{}}
	g.h.svc.eng = eng
	audits := &fakeAudit{}
	g.h.audits = audits
	g.h.rbac = keysRBAC{"ingress.manage": true}
	if code, _, raw := g.call("POST", "/controller?env=e1", map[string]string{"acmeEmail": "ops@example.com"}, true); code != http.StatusCreated {
		t.Fatalf("install: %d %s", code, raw)
	}
	code, out, raw := g.call("POST", "/routes?env=e1", map[string]any{"host": "app.example.com", "target": "web", "port": 80}, true)
	if code != http.StatusCreated {
		t.Fatalf("route: %d %s", code, raw)
	}
	eng.images, eng.removed, eng.current = nil, nil, controllerImage
	mux := g.mux.(interface {
		Get(string, http.HandlerFunc)
		Put(string, http.HandlerFunc)
		Post(string, http.HandlerFunc)
		Delete(string, http.HandlerFunc)
	})
	mux.Get("/waf", g.h.HandleWAF)
	mux.Put("/waf", g.h.HandleWAFSettings)
	mux.Get("/waf/events", g.h.HandleWAFEvents)
	mux.Put("/routes/{id}/waf", g.h.HandleRouteWAFMode)
	mux.Post("/routes/{id}/waf/exclusions", g.h.HandleWAFExclusionAdd)
	mux.Delete("/routes/{id}/waf/exclusions/{exId}", g.h.HandleWAFExclusionRemove)
	mux.Post("/controller/upgrade", g.h.HandleUpgrade)
	return g, eng, audits, out["data"].(map[string]any)["id"].(string)
}

func (g *rig) storedImage(t *testing.T) string {
	t.Helper()
	c, err := g.h.svc.st.controller(context.Background(), "e1")
	if err != nil || c == nil {
		t.Fatalf("controller: %v %v", c, err)
	}
	return c.Image
}

func (g *rig) routeMode(t *testing.T, id string) WAFMode {
	t.Helper()
	r, err := g.h.svc.st.route(context.Background(), "e1", id)
	if err != nil {
		t.Fatal(err)
	}
	return r.WAFMode
}

func TestFirstEnableNeedsConfirmAndSwitchesTheImageOnce(t *testing.T) {
	g, eng, audits, id := wafRig(t)
	code, out, _ := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "detect"}, true)
	if code != http.StatusConflict || out["code"] != "ingress.waf.switch_unconfirmed" {
		t.Fatalf("unconfirmed first enable: %d %v", code, out)
	}
	if len(eng.images) != 0 || g.routeMode(t, id) != WAFOff {
		t.Fatalf("an unconfirmed enable touched the controller or the route: %v %s", eng.images, g.routeMode(t, id))
	}

	code, out, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "detect", "confirm": true}, true)
	if code != http.StatusOK {
		t.Fatalf("confirmed enable: %d %s", code, raw)
	}
	if out["data"].(map[string]any)["switched"] != true || g.storedImage(t) != testWAFImage {
		t.Fatalf("not switched: %s, stored %s", raw, g.storedImage(t))
	}
	if len(eng.images) != 1 || eng.images[0] != testWAFImage || !strings.Contains(eng.configSeen[testWAFImage], "coraza_waf {") {
		t.Fatalf("installs %v; config:\n%s", eng.images, eng.configSeen[testWAFImage])
	}
	if _, ok := audits.find("plugin.ingress.controller.upgraded"); !ok {
		t.Fatal("the first enable did not write controller.upgraded")
	}
	ev, ok := audits.find("plugin.ingress.waf.mode_changed")
	if !ok || ev.fields["severity"] != "info" {
		t.Fatalf("mode_changed audit = %+v %v", ev, ok)
	}
	settings, _ := g.h.svc.st.wafSettings(context.Background(), "e1")
	if settings.ImageSwitchedAt == "" {
		t.Fatal("image_switched_at was not recorded")
	}

	eng.images = nil
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "block"}, true); code != http.StatusOK {
		t.Fatalf("a second change needs no switch and no confirm: %d %s", code, raw)
	}
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "off"}, true); code != http.StatusOK {
		t.Fatalf("off: %d %s", code, raw)
	}
	if len(eng.images) != 0 || g.storedImage(t) != testWAFImage {
		t.Fatalf("turning the firewall off moved the image: %v %s", eng.images, g.storedImage(t))
	}
	if ev, _ := audits.find("plugin.ingress.waf.mode_changed"); ev.fields["severity"] != "warning" {
		t.Fatalf("a mode decrease must audit at warning, got %+v", ev)
	}
	_, status, _ := g.call("GET", "/controller?env=e1", nil, true)
	if status["data"].(map[string]any)["upgradeAvailable"] != false {
		t.Fatal("a switched controller must not offer an 'upgrade' back to the stock image")
	}
}

func TestFirstEnableAlsoNeedsIngressManage(t *testing.T) {
	for name, rbac := range map[string]permChecker{"without ingress.manage": keysRBAC{}, "without an RBAC handle": nil} {
		g, eng, _, id := wafRig(t)
		g.h.rbac = rbac
		code, out, _ := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "detect", "confirm": true}, true)
		if code != http.StatusForbidden || out["code"] != "ingress.waf.switch_needs_manage" {
			t.Fatalf("%s: %d %v", name, code, out)
		}
		if len(eng.images) != 0 || g.routeMode(t, id) != WAFOff {
			t.Fatalf("%s: a refused switch touched the controller or the route", name)
		}
	}
	g, _, _, id := wafRig(t)
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "detect", "confirm": true}, true); code != http.StatusOK {
		t.Fatalf("with ingress.manage: %d %s", code, raw)
	}
	g.h.rbac = keysRBAC{}
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "block"}, true); code != http.StatusOK {
		t.Fatalf("a change on an active controller needs only ingress.waf.manage: %d %s", code, raw)
	}
}

func TestTiedPrefixesAreRefusedAndExistingOnesFlagged(t *testing.T) {
	g, _, _, _ := wafRig(t)
	route := func(prefix string) map[string]any {
		return map[string]any{"host": "app.example.com", "pathPrefix": prefix, "target": "web", "port": 80}
	}
	code, out, raw := g.call("POST", "/routes?env=e1", route("/api"), true)
	if code != http.StatusCreated {
		t.Fatalf("/api: %d %s", code, raw)
	}
	apiID := out["data"].(map[string]any)["id"].(string)
	for _, tied := range []string{"/api/", "/API", "/Api/"} {
		if code, out, _ := g.call("POST", "/routes?env=e1", route(tied), true); code != http.StatusConflict || out["code"] != "ingress.route_prefix_taken" {
			t.Errorf("create %q: %d %v", tied, code, out)
		}
	}
	if code, out, _ := g.call("POST", "/routes?env=e1", route("/api"), true); code != http.StatusConflict || out["code"] != "ingress.route_exists" {
		t.Errorf("exact duplicate: %d %v", code, out)
	}
	if code, _, raw := g.call("POST", "/routes?env=e1", map[string]any{"host": "other.example.com", "pathPrefix": "/API", "target": "web", "port": 80}, true); code != http.StatusCreated {
		t.Errorf("the same prefix on another host is fine: %d %s", code, raw)
	}
	code, out, raw = g.call("POST", "/routes?env=e1", route("/apix"), true)
	if code != http.StatusCreated {
		t.Fatalf("/apix: %d %s", code, raw)
	}
	apixID := out["data"].(map[string]any)["id"].(string)
	if code, out, _ := g.call("PUT", "/routes/"+apixID+"?env=e1", route("/Api/"), true); code != http.StatusConflict || out["code"] != "ingress.route_prefix_taken" {
		t.Errorf("update onto a tie: %d %v", code, out)
	}
	if code, _, raw := g.call("PUT", "/routes/"+apiID+"?env=e1", route("/api/"), true); code != http.StatusOK {
		t.Errorf("a route may change its own prefix's case or slash: %d %s", code, raw)
	}

	// A tie saved before the check existed is flagged in the overview.
	r, err := g.h.svc.st.route(context.Background(), "e1", apixID)
	if err != nil {
		t.Fatal(err)
	}
	r.PathPrefix = "/API"
	// A database that predates the unique key is simulated by dropping it.
	if _, err := g.h.svc.st.db.Exec(context.Background(), "DROP INDEX uq_plugin_addon_ingress_routes_prefix"); err != nil {
		t.Fatal(err)
	}
	if err := g.h.svc.st.updateRoute(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	_, view, _ := g.call("GET", "/waf?env=e1", nil, true)
	flagged := 0
	for _, rt := range view["data"].(map[string]any)["routes"].([]any) {
		if rt.(map[string]any)["prefixConflict"] == true {
			flagged++
		}
	}
	if flagged != 2 {
		t.Fatalf("flagged %d routes, want the two tied ones", flagged)
	}
	conflicts, err := g.h.svc.PrefixConflicts(context.Background())
	if err != nil || len(conflicts["e1"]) != 2 {
		t.Fatalf("startup check: %v %v", conflicts, err)
	}
}

func TestLooseningSettingsIsAuditedAtWarning(t *testing.T) {
	g, _, audits, _ := wafRig(t)
	cases := []struct {
		body     map[string]int
		severity string
	}{
		{map[string]int{"paranoiaLevel": 3, "inboundThreshold": 5, "requestBodyLimitMiB": 32}, "info"},
		{map[string]int{"paranoiaLevel": 2, "inboundThreshold": 5, "requestBodyLimitMiB": 32}, "warning"},
		{map[string]int{"paranoiaLevel": 2, "inboundThreshold": 10, "requestBodyLimitMiB": 32}, "warning"},
		{map[string]int{"paranoiaLevel": 2, "inboundThreshold": 7, "requestBodyLimitMiB": 64}, "info"},
	}
	for i, c := range cases {
		if code, _, raw := g.call("PUT", "/waf?env=e1", c.body, true); code != http.StatusOK {
			t.Fatalf("case %d: %d %s", i, code, raw)
		}
		if ev, ok := audits.find("plugin.ingress.waf.settings_changed"); !ok || ev.fields["severity"] != c.severity {
			t.Fatalf("case %d: audit %+v, want severity %s", i, ev, c.severity)
		}
	}
	settings, _ := g.h.svc.st.wafSettings(context.Background(), "e1")
	if settings.RequestBodyLimitMiB != 64 {
		t.Fatalf("body limit not stored: %+v", settings)
	}
	for _, bad := range []int{0, 1025} {
		code, out, _ := g.call("PUT", "/waf?env=e1", map[string]int{"paranoiaLevel": 1, "inboundThreshold": 5, "requestBodyLimitMiB": bad}, true)
		if code != http.StatusBadRequest || out["code"] != "ingress.waf.invalid_settings" {
			t.Fatalf("body limit %d: %d %v", bad, code, out)
		}
	}
}

func TestFailedFirstEnableRollsBackImageAndMode(t *testing.T) {
	cases := map[string]func(*upgradeEngine){
		"the WAF image does not start":        func(e *upgradeEngine) { e.failRun = testWAFImage },
		"the WAF image cannot be created":     func(e *upgradeEngine) { e.failImage = testWAFImage },
		"the proxy rejects the configuration": func(e *upgradeEngine) { e.applyErr = errors.Join(ErrConfigRejected, errors.New("coraza")) },
	}
	for name, fail := range cases {
		g, eng, audits, id := wafRig(t)
		fail(eng)
		code, out, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "block", "confirm": true}, true)
		if code != http.StatusBadGateway || out["code"] != "ingress.upgrade_failed" {
			t.Fatalf("%s: %d %s", name, code, raw)
		}
		if eng.current != controllerImage || g.storedImage(t) != controllerImage {
			t.Fatalf("%s: runs %q, stored %q; want the stock image back", name, eng.current, g.storedImage(t))
		}
		if g.routeMode(t, id) != WAFOff {
			t.Fatalf("%s: route mode %q survived a failed switch", name, g.routeMode(t, id))
		}
		if settings, _ := g.h.svc.st.wafSettings(context.Background(), "e1"); settings.ImageSwitchedAt != "" {
			t.Fatalf("%s: a failed switch recorded image_switched_at", name)
		}
		if _, ok := audits.find("plugin.ingress.waf.mode_changed"); ok {
			t.Fatalf("%s: a failed change was audited as done", name)
		}
	}
}

func TestEnableRefusedWithoutAPinnedImage(t *testing.T) {
	g, eng, _, id := wafRig(t)
	pinnedCaddyWAFImage = ""
	code, out, _ := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "detect", "confirm": true}, true)
	if code != http.StatusConflict || out["code"] != "ingress.waf.image_unavailable" || len(eng.images) != 0 {
		t.Fatalf("unpinned: %d %v %v", code, out, eng.images)
	}
	_, view, _ := g.call("GET", "/waf?env=e1", nil, true)
	if view["data"].(map[string]any)["imageAvailable"] != false {
		t.Fatal("the overview must say the image is unavailable")
	}
}

func TestWAFInputIsValidated(t *testing.T) {
	g, _, _, id := wafRig(t)
	for name, c := range map[string]struct {
		method, path string
		body         any
		code         string
	}{
		"unknown mode":      {"PUT", "/routes/" + id + "/waf?env=e1", map[string]any{"mode": "strict"}, "ingress.waf.invalid_mode"},
		"paranoia 0":        {"PUT", "/waf?env=e1", map[string]any{"paranoiaLevel": 0, "inboundThreshold": 5, "requestBodyLimitMiB": 32}, "ingress.waf.invalid_settings"},
		"directive in name": {"POST", "/routes/" + id + "/waf/exclusions?env=e1", map[string]any{"kind": "target", "ruleId": 942100, "targetKind": "args", "targetName": "q\" \"id:1,ctl:ruleEngine=Off"}, "ingress.waf.invalid_exclusion"},
		"local rule id":     {"POST", "/routes/" + id + "/waf/exclusions?env=e1", map[string]any{"kind": "rule", "ruleId": 10002}, "ingress.waf.invalid_exclusion"},
		"bad since":         {"GET", "/waf/events?env=e1&since=yesterday", nil, "ingress.waf.invalid_since"},
	} {
		code, out, _ := g.call(c.method, c.path, c.body, true)
		if code != http.StatusBadRequest || out["code"] != c.code {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if code, out, _ := g.call("POST", "/routes/nope/waf/exclusions?env=e1", map[string]any{"kind": "rule", "ruleId": 942100}, true); code != http.StatusNotFound || out["code"] != "ingress.route_not_found" {
		t.Errorf("exclusion on an unknown route: %d %v", code, out)
	}
	if code, _, _ := g.call("GET", "/waf?env=e1", nil, false); code != http.StatusUnauthorized {
		t.Errorf("unauthenticated read: %d", code)
	}
}

func TestExclusionsAreAppliedAuditedAndRemoved(t *testing.T) {
	g, eng, audits, id := wafRig(t)
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "detect", "confirm": true}, true); code != http.StatusOK {
		t.Fatalf("enable: %d %s", code, raw)
	}
	code, out, raw := g.call("POST", "/routes/"+id+"/waf/exclusions?env=e1",
		map[string]any{"kind": "target", "ruleId": 942100, "targetKind": "args", "targetName": "search", "note": "false positive"}, true)
	if code != http.StatusCreated {
		t.Fatalf("add: %d %s", code, raw)
	}
	exID := out["data"].(map[string]any)["id"].(string)
	last := eng.applies[len(eng.applies)-1]
	if !strings.Contains(last, "ctl:ruleRemoveTargetById=942100;ARGS:search") {
		t.Fatalf("the exclusion was not applied:\n%s", last)
	}
	if ev, ok := audits.find("plugin.ingress.waf.exclusion_added"); !ok || ev.fields["severity"] != "warning" {
		t.Fatalf("exclusion_added audit = %+v %v", ev, ok)
	}
	if code, out, _ := g.call("DELETE", "/routes/other/waf/exclusions/"+exID+"?env=e1", nil, true); code != http.StatusNotFound {
		t.Fatalf("removal through another route: %d %v", code, out)
	}
	if code, _, raw := g.call("DELETE", "/routes/"+id+"/waf/exclusions/"+exID+"?env=e1", nil, true); code != http.StatusOK {
		t.Fatalf("remove: %d %s", code, raw)
	}
	if last := eng.applies[len(eng.applies)-1]; strings.Contains(last, "ruleRemoveTargetById") {
		t.Fatalf("the removed exclusion is still applied:\n%s", last)
	}
	if ev, ok := audits.find("plugin.ingress.waf.exclusion_removed"); !ok || ev.fields["severity"] != "warning" {
		t.Fatalf("exclusion_removed audit = %+v %v", ev, ok)
	}
	if code, out, _ := g.call("DELETE", "/routes/"+id+"/waf/exclusions/"+exID+"?env=e1", nil, true); code != http.StatusNotFound || out["code"] != "ingress.waf.exclusion_not_found" {
		t.Fatalf("second removal: %d %v", code, out)
	}
}

func TestRoutesStoredWithAModeInstallStraightOntoTheWAFImage(t *testing.T) {
	g, eng, _, id := wafRig(t)
	if code, _, _ := g.call("DELETE", "/controller?env=e1", nil, true); code != http.StatusOK {
		t.Fatal("uninstall")
	}
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "block"}, true); code != http.StatusOK {
		t.Fatalf("mode without a controller: %d %s", code, raw)
	}
	eng.images = nil
	if code, _, raw := g.call("POST", "/controller?env=e1", map[string]string{"acmeEmail": "ops@example.com"}, true); code != http.StatusCreated {
		t.Fatalf("install: %d %s", code, raw)
	}
	if len(eng.images) != 1 || eng.images[0] != testWAFImage || g.storedImage(t) != testWAFImage {
		t.Fatalf("installed %v, stored %s", eng.images, g.storedImage(t))
	}
}
