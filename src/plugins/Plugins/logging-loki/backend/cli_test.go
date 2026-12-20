// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type cliRecorder struct {
	root plugin.CLIRoot
	cmds []plugin.CLICommand
}

func (c *cliRecorder) Root(r plugin.CLIRoot) error     { c.root = r; return nil }
func (c *cliRecorder) Add(cmd plugin.CLICommand) error { c.cmds = append(c.cmds, cmd); return nil }

// wantGate is the key plugin.yaml gates each route with.
var wantGate = map[string]string{
	"GET /api/loki/store":                   "loki.view",
	"POST /api/loki/store":                  "loki.manage",
	"POST /api/loki/store/connect":          "loki.manage",
	"DELETE /api/loki/store":                "loki.delete",
	"POST /api/loki/store/test":             "loki.manage",
	"GET /api/loki/shippers":                "loki.view",
	"POST /api/loki/shippers/{env}":         "loki.manage",
	"DELETE /api/loki/shippers/{env}":       "loki.delete",
	"GET /api/loki/shippers/{env}/manifest": "loki.manage",
	"GET /api/loki/kubernetes-manifest":     "loki.manage",
	"PUT /api/loki/tenants/{env}":           "loki.manage",
	"POST /api/loki/query":                  "loki.query",
	"GET /api/loki/labels":                  "loki.query",
}

// cliDeferred are routes with no command: the store's deploy, connect, test and removal and the
// manifests are interface flows, and a query command must go through the host's stored-logs route
// (logs.view and loki.query together), which a plugin command cannot declare.
var cliDeferred = map[string]bool{
	"POST /api/loki/store": true, "POST /api/loki/store/connect": true, "DELETE /api/loki/store": true,
	"POST /api/loki/store/test": true, "GET /api/loki/shippers/{env}/manifest": true,
	"GET /api/loki/kubernetes-manifest": true, "POST /api/loki/query": true, "GET /api/loki/labels": true,
}

// The host refuses a command whose route is undeclared or whose Needs differs from the route's
// gate; this catches the same drift before a load does.
func TestCLICommandsMatchDeclaredRoutes(t *testing.T) {
	rec := &cliRecorder{}
	if err := Plugin.(plugin.CLIProvider).RegisterCLI(rec); err != nil {
		t.Fatal(err)
	}
	if rec.root.Name != "loki" {
		t.Fatalf("root %q", rec.root.Name)
	}
	seen := map[string]bool{}
	for _, c := range rec.cmds {
		p := strings.Join(c.Path, " ")
		if seen[p] {
			t.Errorf("duplicate command %q", p)
		}
		seen[p] = true
		want, ok := wantGate[c.Method+" "+c.Route]
		if !ok || want != c.Needs {
			t.Errorf("%q: %s %s needs %q, the route enforces %q", p, c.Method, c.Route, c.Needs, want)
		}
		for _, a := range c.Args {
			if !strings.Contains(c.Route, "{"+a+"}") {
				t.Errorf("%q: argument %s fills no placeholder", p, a)
			}
		}
		if strings.Contains(c.Route, "{env}") && !c.EnvScoped {
			t.Errorf("%q: the route reads ?env= and the path, so the command must be env-scoped", p)
		}
		if c.Kind == plugin.CLIAction && strings.HasSuffix(p, "remove") && c.Risk != plugin.RiskIrreversible {
			t.Errorf("%q removes a shipper and must be irreversible", p)
		}
		if c.Kind == plugin.CLIList && len(c.Columns) == 0 {
			t.Errorf("%q lists with no columns", p)
		}
	}
	for route := range wantGate {
		covered := cliDeferred[route] && !routeHasCommand(rec.cmds, route)
		covered = covered || routeHasCommand(rec.cmds, route)
		if !covered {
			t.Errorf("%s has no CLI command and is not deferred", route)
		}
	}
	for _, route := range []string{"GET /api/loki/store", "GET /api/loki/shippers", "POST /api/loki/shippers/{env}", "DELETE /api/loki/shippers/{env}", "PUT /api/loki/tenants/{env}"} {
		if !routeHasCommand(rec.cmds, route) {
			t.Errorf("%s lost its command", route)
		}
	}
}

func routeHasCommand(cmds []plugin.CLICommand, route string) bool {
	for _, c := range cmds {
		if c.Method+" "+c.Route == route {
			return true
		}
	}
	return false
}

// TestWantGateMatchesTheManifest keeps the table above honest against plugin.yaml itself.
func TestWantGateMatchesTheManifest(t *testing.T) {
	raw, err := readManifestFile()
	if err != nil {
		t.Skip("plugin.yaml not readable from the test directory")
	}
	for route, key := range wantGate {
		parts := strings.SplitN(route, " ", 2)
		block := "method: " + parts[0] + "\n      path: \"" + parts[1] + "\"\n      requires_permission: \"" + key + "\""
		if !strings.Contains(strings.ReplaceAll(raw, "\r\n", "\n"), block) {
			t.Errorf("plugin.yaml does not gate %s with %s", route, key)
		}
	}
}

func readManifestFile() (string, error) {
	b, err := os.ReadFile("../plugin.yaml")
	return string(b), err
}
