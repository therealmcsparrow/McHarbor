// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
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
// manifests are interface flows, and the labels route only feeds the Logs page's filter pickers.
var cliDeferred = map[string]bool{
	"POST /api/loki/store": true, "POST /api/loki/store/connect": true, "DELETE /api/loki/store": true,
	"POST /api/loki/store/test": true, "GET /api/loki/shippers/{env}/manifest": true,
	"GET /api/loki/kubernetes-manifest": true, "GET /api/loki/labels": true,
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

// TestQueryCommandFieldsAreOnTheQueryRequest: every body flag of `loki query` lands in a field the
// route reads, so a renamed JSON tag cannot leave a flag that silently filters nothing.
func TestQueryCommandFieldsAreOnTheQueryRequest(t *testing.T) {
	var cmd plugin.CLICommand
	for _, c := range lokiCLICommands() {
		if strings.Join(c.Path, " ") == "query" {
			cmd = c
		}
	}
	if cmd.Route != "/api/loki/query" || !cmd.EnvScoped || cmd.Needs != "loki.query" {
		t.Fatalf("query command %+v", cmd)
	}
	raw := map[string]any{}
	for _, f := range cmd.Flags {
		parts := strings.Split(f.Field, ".")
		if len(parts) == 2 && parts[0] == "labels" {
			if !slices.Contains(filterKeys, parts[1]) {
				t.Errorf("flag --%s filters on %q, which the route refuses", f.Name, parts[1])
			}
			raw["labels"] = map[string]any{parts[1]: "x"}
			continue
		}
		switch f.Type {
		case plugin.FlagInt:
			raw[f.Field] = 5
		default:
			raw[f.Field] = "x"
		}
		var probe queryRequest
		one, err := json.Marshal(map[string]any{f.Field: raw[f.Field]})
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(one))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&probe); err != nil && !strings.Contains(err.Error(), "parsing time") {
			t.Errorf("flag --%s does not map to a queryRequest field: %v", f.Name, err)
		}
	}
}
