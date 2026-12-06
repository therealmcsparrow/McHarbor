// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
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

// cliDeferred are routes whose commands are written down but not built yet:
// .references/todo/2026-12-04-1545-addon-podman-cli.md, "Deferred: quadlets".
var cliDeferred = map[string]bool{
	"GET /api/podman/quadlets":                  true,
	"GET /api/podman/quadlets/{name}":           true,
	"PUT /api/podman/quadlets/{name}":           true,
	"DELETE /api/podman/quadlets/{name}":        true,
	"POST /api/podman/quadlets/{name}/{action}": true,
	// The data-root steps are driven by the host's move (mcharbor env data-root move); a plugin
	// command for them is written down in .references/todo/2026-12-05-1759-addon-podman-cli.md.
	"GET " + dataRootPath:               true,
	"POST " + dataRootPath + "/stop":    true,
	"POST " + dataRootPath + "/repoint": true,
	"POST " + dataRootPath + "/start":   true,
	"GET " + dataRootPath + "/health":   true,
}

// The host refuses a command whose route is undeclared or whose Needs differs
// from the route's gate; this catches the same drift before a load does.
func TestCLICommandsMatchDeclaredRoutes(t *testing.T) {
	rec := &cliRecorder{}
	if err := Plugin.(plugin.CLIProvider).RegisterCLI(rec); err != nil {
		t.Fatal(err)
	}
	if rec.root.Name != "podman" {
		t.Fatalf("root %q", rec.root.Name)
	}
	paths := map[string]bool{}
	for _, c := range rec.cmds {
		p := strings.Join(c.Path, " ")
		if paths[p] {
			t.Errorf("duplicate command %q", p)
		}
		paths[p] = true
		want, ok := wantGate[c.Method+" "+c.Route]
		if !ok || want != c.Needs {
			t.Errorf("%q: %s %s needs %q, the route enforces %q", p, c.Method, c.Route, c.Needs, want)
		}
		for _, a := range c.Args {
			if !strings.Contains(c.Route, "{"+a+"}") {
				t.Errorf("%q: argument %s fills no placeholder", p, a)
			}
		}
		if c.Kind == plugin.CLIAction && strings.HasSuffix(p, "rm") && c.Risk != plugin.RiskIrreversible {
			t.Errorf("%q removes a pod and must be irreversible", p)
		}
		if c.Kind == plugin.CLIList && len(c.Columns) == 0 {
			t.Errorf("%q lists with no columns", p)
		}
	}
	for route := range wantGate {
		covered := cliDeferred[route]
		for _, c := range rec.cmds {
			if c.Method+" "+c.Route == route {
				covered = true
			}
		}
		if !covered {
			t.Errorf("%s has no CLI command", route)
		}
	}
}
