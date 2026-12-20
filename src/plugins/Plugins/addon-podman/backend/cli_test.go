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

// cliDeferred are routes deliberately left without a command.
var cliDeferred = map[string]bool{
	// The data-root stop, start and repoint steps are the host move engine's: run by hand they
	// can leave a pod pointing at a folder the engine does not know about.
	"POST " + dataRootPath + "/stop":    true,
	"POST " + dataRootPath + "/repoint": true,
	"POST " + dataRootPath + "/start":   true,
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

// reservedCLIFlags are the mcharbor CLI's persistent flags; the CLI silently drops a plugin flag
// with one of these names, so the flag would never reach the route.
var reservedCLIFlags = map[string]bool{
	"context": true, "url": true, "env": true, "ca-file": true, "insecure": true,
	"output": true, "json": true, "yaml": true, "yes": true, "confirm": true,
	"timeout": true, "help": true, "data": true, "output-file": true, "force": true,
	"console": true, "listen": true,
}

func TestCLIFlagsAvoidReservedNames(t *testing.T) {
	rec := &cliRecorder{}
	if err := Plugin.(plugin.CLIProvider).RegisterCLI(rec); err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.cmds {
		for _, f := range c.Flags {
			if reservedCLIFlags[f.Name] {
				t.Errorf("%q: --%s is a persistent CLI flag and would be dropped", strings.Join(c.Path, " "), f.Name)
			}
		}
	}
}

// TestCLIQuadletAndDataRootCommands pins the shape the commands rely on: the unit text and the
// kube YAML travel as body strings, and the health ref is a required query flag.
func TestCLIQuadletAndDataRootCommands(t *testing.T) {
	rec := &cliRecorder{}
	if err := Plugin.(plugin.CLIProvider).RegisterCLI(rec); err != nil {
		t.Fatal(err)
	}
	by := map[string]plugin.CLICommand{}
	for _, c := range rec.cmds {
		by[strings.Join(c.Path, " ")] = c
	}
	for _, name := range []string{"quadlets list", "quadlets get", "quadlets put", "quadlets rm", "quadlets action", "data-root list", "data-root health"} {
		if _, ok := by[name]; !ok {
			t.Errorf("command %q is missing", name)
		}
	}
	if c := by["quadlets rm"]; c.Risk != plugin.RiskIrreversible {
		t.Errorf("quadlets rm risk %v", c.Risk)
	}
	put := by["quadlets put"]
	if put.Body != plugin.BodyBoth || len(put.Flags) != 1 || put.Flags[0].Field != "content" || put.Flags[0].Target != plugin.TargetBody {
		t.Errorf("quadlets put must send --content as the body field %q: %+v", "content", put.Flags)
	}
	health := by["data-root health"]
	if len(health.Flags) != 1 || health.Flags[0].Field != "ref" || !health.Flags[0].Required || health.Flags[0].Target != plugin.TargetQuery {
		t.Errorf("data-root health needs a required query flag ref: %+v", health.Flags)
	}
	for _, name := range []string{"stop", "start", "repoint"} {
		if _, ok := by["data-root "+name]; ok {
			t.Errorf("data-root %s belongs to the host move engine and must stay without a command", name)
		}
	}
}
