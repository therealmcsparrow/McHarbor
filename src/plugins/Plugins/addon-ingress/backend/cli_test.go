// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type fakeCLIRegistry struct {
	root     *plugin.CLIRoot
	commands []plugin.CLICommand
}

func (f *fakeCLIRegistry) Root(root plugin.CLIRoot) error {
	f.root = &root
	return nil
}

func (f *fakeCLIRegistry) Add(cmd plugin.CLICommand) error {
	f.commands = append(f.commands, cmd)
	return nil
}

type fakeRouteRegistry struct{ mounted map[string]bool }

func (f *fakeRouteRegistry) record(method, path string) {
	if f.mounted == nil {
		f.mounted = map[string]bool{}
	}
	f.mounted[strings.ToUpper(method)+" "+path] = true
}
func (f *fakeRouteRegistry) Public(m, p string, _ http.HandlerFunc)    { f.record(m, p) }
func (f *fakeRouteRegistry) Auth(m, p string, _ http.HandlerFunc)      { f.record(m, p) }
func (f *fakeRouteRegistry) Protected(m, p string, _ http.HandlerFunc) { f.record(m, p) }

var (
	reRouteMethod = regexp.MustCompile(`^\s*-\s+method:\s*"?([A-Za-z]+)"?\s*$`)
	reRoutePath   = regexp.MustCompile(`^\s+path:\s*"([^"]+)"\s*$`)
	reRouteNeeds  = regexp.MustCompile(`^\s+requires_permission:\s*"([^"]*)"\s*$`)
	reSection     = regexp.MustCompile(`^  ([a-z_]+):\s*$`)
)

// manifestPerms maps "METHOD path" to the permission plugin.yaml declares.
func manifestPerms(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	in := false
	method, path, needs := "", "", ""
	flush := func() {
		if method != "" && path != "" {
			out[strings.ToUpper(method)+" "+path] = needs
		}
		method, path, needs = "", "", ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if m := reSection.FindStringSubmatch(line); m != nil {
			flush()
			in = m[1] == "routes"
			continue
		}
		if !in {
			continue
		}
		if m := reRouteMethod.FindStringSubmatch(line); m != nil {
			flush()
			method = m[1]
		} else if m := reRoutePath.FindStringSubmatch(line); m != nil {
			path = m[1]
		} else if m := reRouteNeeds.FindStringSubmatch(line); m != nil {
			needs = m[1]
		}
	}
	flush()
	if len(out) == 0 {
		t.Fatal("parsed no routes out of plugin.yaml")
	}
	return out
}

func declared(t *testing.T) *fakeCLIRegistry {
	t.Helper()
	reg := &fakeCLIRegistry{}
	if err := (&IngressPlugin{}).RegisterCLI(reg); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestCLIRootAndPathsAreUnique(t *testing.T) {
	reg := declared(t)
	if reg.root == nil || reg.root.Name != "ingress" || reg.root.Short == "" {
		t.Fatalf("bad root: %+v", reg.root)
	}
	seen := map[string]bool{}
	for _, c := range reg.commands {
		p := strings.Join(c.Path, " ")
		if seen[p] {
			t.Errorf("duplicate command %q", p)
		}
		seen[p] = true
		if c.Short == "" {
			t.Errorf("%s: no short description", p)
		}
	}
	for _, want := range []string{"route list", "route add", "route rm", "cert list", "controller status", "controller reload"} {
		if !seen[want] {
			t.Errorf("command %q is missing", want)
		}
	}
	if seen["cert renew"] {
		t.Error("cert renew has no route and must not be declared")
	}
}

func TestCLICommandsMatchManifestAndMountedRoutes(t *testing.T) {
	reg := declared(t)
	manifest := manifestPerms(t)
	routes := &fakeRouteRegistry{}
	if err := (&IngressPlugin{}).RegisterRoutes(routes); err != nil {
		t.Fatal(err)
	}
	for _, c := range reg.commands {
		p := strings.Join(c.Path, " ")
		key := strings.ToUpper(c.Method) + " " + c.Route
		needs, ok := manifest[key]
		if !ok {
			t.Errorf("%s: %s is not declared in plugin.yaml", p, key)
			continue
		}
		if needs != c.Needs {
			t.Errorf("%s: needs %q, plugin.yaml declares %q", p, c.Needs, needs)
		}
		if !routes.mounted[key] {
			t.Errorf("%s: %s is not mounted", p, key)
		}
		if !c.EnvScoped {
			t.Errorf("%s: every ingress route reads ?env=, so the command must be EnvScoped", p)
		}
	}
}

func TestCLIRouteRmIsDestructive(t *testing.T) {
	for _, c := range declared(t).commands {
		if strings.Join(c.Path, " ") != "route rm" {
			continue
		}
		if c.Risk != plugin.RiskIrreversible || c.Method != http.MethodDelete || !reflect.DeepEqual(c.Args, []string{"id"}) {
			t.Errorf("route rm = risk %v method %s args %v", c.Risk, c.Method, c.Args)
		}
		return
	}
	t.Fatal("route rm not declared")
}

// TestCLIColumnsAreResponseFields checks every column path and every body flag
// field against the JSON tags the handlers actually marshal or decode.
func TestCLIColumnsAreResponseFields(t *testing.T) {
	tags := func(v any) map[string]bool {
		out := map[string]bool{}
		rt := reflect.TypeOf(v)
		for i := 0; i < rt.NumField(); i++ {
			if n := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]; n != "" && n != "-" {
				out[n] = true
			}
		}
		return out
	}
	byRoute := map[string]map[string]bool{
		"/api/ingress/routes":       tags(Route{}),
		"/api/ingress/certificates": tags(CertInfo{}),
		"/api/ingress/controller":   tags(ControllerStatus{}),
		"/api/ingress/waf/events":   tags(WAFEvent{}),
	}
	wafSettings, wafMode, wafExclusion := tags(WAFSettingsRequest{}), tags(WAFModeRequest{}), tags(WAFExclusionRequest{})
	routeInput := tags(RouteInput{})
	for _, c := range declared(t).commands {
		input := routeInput
		switch c.Route {
		case "/api/ingress/controller/upgrade":
			input = tags(UpgradeRequest{})
		case "/api/ingress/waf":
			input = wafSettings
		case "/api/ingress/routes/{id}/waf":
			input = wafMode
		case "/api/ingress/routes/{id}/waf/exclusions":
			input = wafExclusion
		}
		p := strings.Join(c.Path, " ")
		for _, col := range c.Columns {
			if c.Route == "/api/ingress/waf" {
				continue
			}
			if !byRoute[c.Route][col.Path] {
				t.Errorf("%s: column %s reads %q, which the response does not carry", p, col.Header, col.Path)
			}
		}
		for _, f := range c.Flags {
			if f.Target == plugin.TargetBody && !input[f.Field] {
				t.Errorf("%s: --%s sets %q, which RouteInput does not decode", p, f.Name, f.Field)
			}
		}
	}
	for _, c := range declared(t).commands {
		for _, f := range c.Flags {
			if f.Target == plugin.TargetQuery && c.Route == "/api/ingress/waf/events" && f.Field != "route" && f.Field != "since" {
				t.Errorf("waf events reads only route and since, not %q", f.Field)
			}
		}
	}
	if _, err := json.Marshal(Route{}); err != nil {
		t.Fatal(err)
	}
}

// cliReservedFlags are the mcharbor CLI's persistent flags; the CLI silently drops a plugin flag
// with one of these names, so the flag would never reach the route.
var cliReservedFlags = map[string]bool{
	"context": true, "url": true, "env": true, "ca-file": true, "insecure": true,
	"output": true, "json": true, "yaml": true, "yes": true, "confirm": true,
	"timeout": true, "help": true, "data": true, "output-file": true, "force": true,
	"console": true, "listen": true,
}

func TestCLIFlagsAvoidReservedNames(t *testing.T) {
	for _, c := range declared(t).commands {
		for _, f := range c.Flags {
			if cliReservedFlags[f.Name] {
				t.Errorf("%s: --%s is a persistent CLI flag and would be dropped", strings.Join(c.Path, " "), f.Name)
			}
		}
	}
}

func TestCLIWAFCommands(t *testing.T) {
	by := map[string]plugin.CLICommand{}
	for _, c := range declared(t).commands {
		by[strings.Join(c.Path, " ")] = c
	}
	for _, name := range []string{"waf status", "waf settings", "waf mode", "waf exclude", "waf exclusion rm", "waf events"} {
		if _, ok := by[name]; !ok {
			t.Errorf("command %q is missing", name)
		}
	}
	if c := by["waf mode"]; c.Risk != plugin.RiskDisruptive || !reflect.DeepEqual(c.Args, []string{"id"}) {
		t.Errorf("waf mode risk %v args %v", c.Risk, c.Args)
	}
	if c := by["waf exclusion rm"]; c.Risk != plugin.RiskDisruptive || !reflect.DeepEqual(c.Args, []string{"id", "exId"}) {
		t.Errorf("waf exclusion rm risk %v args %v", c.Risk, c.Args)
	}
	set := by["waf settings"]
	if len(set.Flags) != 3 {
		t.Fatalf("waf settings carries %d flags; the route replaces all three values", len(set.Flags))
	}
	for _, f := range set.Flags {
		if !f.Required {
			t.Errorf("waf settings --%s must be required: an omitted value is sent as 0 and refused", f.Name)
		}
	}
	for _, name := range []string{"waf status", "waf events"} {
		if by[name].Needs != "ingress.waf.view" {
			t.Errorf("%s needs %q", name, by[name].Needs)
		}
	}
}
