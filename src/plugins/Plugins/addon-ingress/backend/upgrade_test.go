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

const oldImage = "caddy:2"

// upgradeEngine records what the controller was made from and removed with, and can fail the
// installation of one image or report the new container as not running.
type upgradeEngine struct {
	*fakeEngine
	images     []string // image of every Install, in order
	removed    []bool   // purge flag of every Remove
	current    string
	failImage  string
	failRun    string
	configSeen map[string]string
}

func (e *upgradeEngine) Install(_ context.Context, _, image, cfg string) error {
	e.images = append(e.images, image)
	e.configSeen[image] = cfg
	if image == e.failImage {
		return errors.New("pulling " + image + " failed")
	}
	e.current = image
	return nil
}

func (e *upgradeEngine) Remove(_ context.Context, _ string, purge bool) error {
	e.removed = append(e.removed, purge)
	e.current = ""
	return nil
}

func (e *upgradeEngine) Inspect(context.Context, string) (*controllerState, error) {
	if e.current == "" {
		return nil, nil
	}
	return &controllerState{Running: e.current != e.failRun, State: "running", Image: e.current}, nil
}

// upgradeRig installs a controller on the old floating image, as one installed before the pin has.
func upgradeRig(t *testing.T) (*rig, *upgradeEngine) {
	t.Helper()
	upgradeSettle = 0
	g := newRig(t)
	eng := &upgradeEngine{fakeEngine: g.eng, configSeen: map[string]string{}}
	g.h.svc.eng = eng
	g.h.svc.st.db.(sqlDB).db.SetMaxOpenConns(1)
	if code, _, raw := g.call("POST", "/controller?env=e1", map[string]string{"acmeEmail": "ops@example.com"}, true); code != http.StatusCreated {
		t.Fatalf("install: %d %s", code, raw)
	}
	c, err := g.h.svc.st.controller(context.Background(), "e1")
	if err != nil || c == nil {
		t.Fatalf("controller: %v %v", c, err)
	}
	c.Image = oldImage
	oldCfg, err := RenderCaddyfileFor(oldImage, c.AcmeEmail, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.LastGood = oldCfg
	if err := g.h.svc.st.saveController(context.Background(), *c); err != nil {
		t.Fatal(err)
	}
	g.call("POST", "/routes?env=e1", map[string]any{"host": "app.example.com", "target": "web", "port": 80}, true)
	eng.images, eng.removed, eng.current = nil, nil, oldImage
	mux := g.mux.(interface {
		Post(string, http.HandlerFunc)
	})
	mux.Post("/controller/upgrade", g.h.HandleUpgrade)
	return g, eng
}

func TestUpgradeSwapsTheImageKeepsTheVolumesAndAppliesTheRoutes(t *testing.T) {
	g, eng := upgradeRig(t)
	_, before, _ := g.call("GET", "/controller?env=e1", nil, true)
	if before["data"].(map[string]any)["upgradeAvailable"] != true {
		t.Fatal("a controller on the old image does not report that an upgrade is available")
	}
	code, out, raw := g.call("POST", "/controller/upgrade?env=e1", map[string]bool{"confirm": true}, true)
	if code != http.StatusOK {
		t.Fatalf("upgrade: %d %s", code, raw)
	}
	data := out["data"].(map[string]any)
	if data["from"] != oldImage || data["to"] != controllerImage {
		t.Fatalf("result = %v", data)
	}
	if len(eng.images) != 1 || eng.images[0] != controllerImage || eng.current != controllerImage {
		t.Fatalf("installs = %v, current %q; want one install of the pinned image", eng.images, eng.current)
	}
	if len(eng.removed) != 1 || eng.removed[0] {
		t.Fatalf("removals = %v, want one that keeps the volumes (purge false)", eng.removed)
	}
	if !strings.Contains(eng.configSeen[controllerImage], "per_host") || !strings.Contains(eng.configSeen[controllerImage], "reverse_proxy web:80") {
		t.Fatalf("the new controller was not given the metrics option and the stored routes:\n%s", eng.configSeen[controllerImage])
	}
	last := g.eng.applies[len(g.eng.applies)-1]
	if !strings.Contains(last, "per_host") {
		t.Fatalf("the routes were not applied again after the upgrade:\n%s", last)
	}
	c, err := g.h.svc.st.controller(context.Background(), "e1")
	if err != nil || c.Image != controllerImage {
		t.Fatalf("stored image = %v, %v", c, err)
	}
	_, status, _ := g.call("GET", "/controller?env=e1", nil, true)
	if status["data"].(map[string]any)["upgradeAvailable"] != false {
		t.Fatal("the controller still reports an upgrade as available")
	}
	if code, out, _ := g.call("POST", "/controller/upgrade?env=e1", map[string]bool{"confirm": true}, true); code != http.StatusConflict || out["code"] != "ingress.already_current" {
		t.Fatalf("second upgrade: %d %v", code, out)
	}
}

func TestUpgradeNeedsConfirmationAndAnInstalledController(t *testing.T) {
	g, eng := upgradeRig(t)
	if code, out, _ := g.call("POST", "/controller/upgrade?env=e1", map[string]bool{"confirm": false}, true); code != http.StatusBadRequest || out["code"] != "ingress.upgrade_unconfirmed" {
		t.Fatalf("unconfirmed: %d %v", code, out)
	}
	if code, _, _ := g.call("POST", "/controller/upgrade?env=e1", map[string]bool{"confirm": true}, false); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d", code)
	}
	if len(eng.images) != 0 || len(eng.removed) != 0 {
		t.Fatalf("a refused upgrade touched the controller: %v %v", eng.images, eng.removed)
	}
	if code, out, _ := g.call("POST", "/controller/upgrade?env=other", map[string]bool{"confirm": true}, true); code != http.StatusConflict || out["code"] != "ingress.not_installed" {
		t.Fatalf("no controller: %d %v", code, out)
	}
}

func TestFailedUpgradeRestoresThePreviousImageAndConfiguration(t *testing.T) {
	cases := map[string]func(*upgradeEngine){
		"the new image cannot be created":     func(e *upgradeEngine) { e.failImage = controllerImage },
		"the new container does not stay up":  func(e *upgradeEngine) { e.failRun = controllerImage },
		"the proxy rejects the configuration": func(e *upgradeEngine) { e.applyErr = errors.Join(ErrConfigRejected, errors.New("line 3")) },
	}
	for name, fail := range cases {
		g, eng := upgradeRig(t)
		fail(eng)
		code, out, raw := g.call("POST", "/controller/upgrade?env=e1", map[string]bool{"confirm": true}, true)
		if code != http.StatusBadGateway || out["code"] != "ingress.upgrade_failed" {
			t.Fatalf("%s: %d %s", name, code, raw)
		}
		if eng.current != oldImage {
			t.Fatalf("%s: the controller runs %q, want the previous %q restored", name, eng.current, oldImage)
		}
		if got := eng.images[len(eng.images)-1]; got != oldImage {
			t.Fatalf("%s: last install %q, want the old image", name, got)
		}
		if cfg := eng.configSeen[oldImage]; strings.Contains(cfg, "per_host") {
			t.Fatalf("%s: the restored controller was given a configuration its Caddy may not accept:\n%s", name, cfg)
		}
		for i, purge := range eng.removed {
			if purge {
				t.Fatalf("%s: removal %d purged the volumes", name, i)
			}
		}
		c, err := g.h.svc.st.controller(context.Background(), "e1")
		if err != nil || c.Image != oldImage {
			t.Fatalf("%s: stored image = %v, %v; want it unchanged", name, c, err)
		}
	}
}

func TestMetricsAskForAnUpgradeFromAnOldController(t *testing.T) {
	g, eng := upgradeRig(t)
	g.h.svc.eng = &scaleEngine{fakeEngine: eng.fakeEngine, raw: metricsSample}
	mux := g.mux.(interface {
		Get(string, http.HandlerFunc)
	})
	mux.Get("/metrics", g.h.HandleMetrics)
	_, out, raw := g.call("GET", "/metrics?env=e1", nil, true)
	data, ok := out["data"].(map[string]any)
	if !ok || data["upgradeRequired"] != true || data["running"] != true || len(data["hosts"].([]any)) != 0 {
		t.Fatalf("metrics of an old controller: %s", raw)
	}
}
