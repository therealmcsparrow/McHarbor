// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"os"
	"regexp"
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

// routeRecorder keeps what RegisterRoutes mounted.
type routeRecorder struct{ protected []string }

func (r *routeRecorder) Public(string, string, http.HandlerFunc) {}
func (r *routeRecorder) Auth(string, string, http.HandlerFunc)   {}
func (r *routeRecorder) Protected(method, path string, _ http.HandlerFunc) {
	r.protected = append(r.protected, method+" "+path)
}

// declaredGates reads every route plugin.yaml declares with the key it requires.
func declaredGates(t *testing.T) map[string]string {
	t.Helper()
	re := regexp.MustCompile(`(?m)- method: (\w+)\s+path: "([^"]+)"\s+requires_permission: "([^"]+)"`)
	out := map[string]string{}
	for _, m := range re.FindAllStringSubmatch(strings.ReplaceAll(manifestText(t), "\r\n", "\n"), -1) {
		out[m[1]+" "+m[2]] = m[3]
	}
	return out
}

// The host refuses a command whose route is undeclared or whose Needs differs from the route's
// gate, and a mounted route plugin.yaml does not declare gets no permission middleware.
func TestCLICommandsMatchDeclaredRoutes(t *testing.T) {
	gates := declaredGates(t)
	routes := &routeRecorder{}
	if err := Plugin.RegisterRoutes(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes.protected) != len(gates) {
		t.Fatalf("mounted %v, plugin.yaml declares %v", routes.protected, gates)
	}
	for _, r := range routes.protected {
		if gates[r] != usePermission {
			t.Errorf("%s is gated on %q, want %q", r, gates[r], usePermission)
		}
	}
	rec := &cliRecorder{}
	if err := Plugin.(plugin.CLIProvider).RegisterCLI(rec); err != nil {
		t.Fatal(err)
	}
	if rec.root.Name != "servicenow" {
		t.Fatalf("root %q", rec.root.Name)
	}
	covered := map[string]bool{}
	for _, c := range rec.cmds {
		p := strings.Join(c.Path, " ")
		route := c.Method + " " + c.Route
		if gates[route] != c.Needs {
			t.Errorf("%q: %s needs %q, the route enforces %q", p, route, c.Needs, gates[route])
		}
		if c.Risk != plugin.RiskSafe || c.Method != http.MethodGet {
			t.Errorf("%q must be a safe GET; it only reads", p)
		}
		if c.Kind == plugin.CLIList && len(c.Columns) == 0 {
			t.Errorf("%q lists with no columns", p)
		}
		hasChannel := false
		for _, f := range c.Flags {
			hasChannel = hasChannel || (f.Name == "channel" && f.Required && f.Target == plugin.TargetQuery && f.Field == "channel")
		}
		if !hasChannel {
			t.Errorf("%q has no required --channel query flag", p)
		}
		covered[route] = true
	}
	for route := range gates {
		if !covered[route] {
			t.Errorf("%s has no CLI command", route)
		}
	}
	for _, want := range []string{"test", "probe", "incidents"} {
		found := false
		for _, c := range rec.cmds {
			found = found || strings.Join(c.Path, " ") == want
		}
		if !found {
			t.Errorf("command %q is missing", want)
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

func manifestText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestManifestVersionAgreesWithTheCompiledSymbol(t *testing.T) {
	m := Plugin.Manifest()
	if !strings.Contains(manifestText(t), "version:  \""+m.Version+"\"") {
		t.Fatalf("plugin.yaml does not carry version %s", m.Version)
	}
}
