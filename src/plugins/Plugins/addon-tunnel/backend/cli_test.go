// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"bytes"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type fakeCLIRegistry struct {
	root     *plugin.CLIRoot
	commands []plugin.CLICommand
}

func (f *fakeCLIRegistry) Root(root plugin.CLIRoot) error { f.root = &root; return nil }
func (f *fakeCLIRegistry) Add(cmd plugin.CLICommand) error {
	f.commands = append(f.commands, cmd)
	return nil
}

type recordingRegistry struct{ mounted map[string]bool }

func (f *recordingRegistry) record(m, p string) {
	if f.mounted == nil {
		f.mounted = map[string]bool{}
	}
	f.mounted[strings.ToUpper(m)+" "+p] = true
}
func (f *recordingRegistry) Public(m, p string, _ http.HandlerFunc)    { f.record(m, p) }
func (f *recordingRegistry) Auth(m, p string, _ http.HandlerFunc)      { f.record(m, p) }
func (f *recordingRegistry) Protected(m, p string, _ http.HandlerFunc) { f.record(m, p) }

var (
	reRouteMethod = regexp.MustCompile(`^\s*-\s+method:\s*"?([A-Za-z]+)"?\s*$`)
	reRoutePath   = regexp.MustCompile(`^\s+path:\s*"([^"]+)"\s*$`)
	reRouteNeeds  = regexp.MustCompile(`^\s+requires_permission:\s*"([^"]*)"\s*$`)
	reAddsKey     = regexp.MustCompile(`^\s+-\s+key:\s*"([^"]+)"`)
	rePermGrammar = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,62}[a-z0-9]$`)
)

// manifestRoutes maps "METHOD path" to the permission plugin.yaml declares, and lists adds_permissions keys.
func manifestRoutes(t *testing.T) (map[string]string, []string) {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	routes, keys := map[string]string{}, []string{}
	var method, path string
	inRoutes := false
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "  routes:"):
			inRoutes = true
		case inRoutes && regexp.MustCompile(`^  [a-z_]+:`).MatchString(line):
			inRoutes = false
		}
		if m := reAddsKey.FindStringSubmatch(line); m != nil && !inRoutes {
			keys = append(keys, m[1])
		}
		if !inRoutes {
			continue
		}
		if m := reRouteMethod.FindStringSubmatch(line); m != nil {
			method = strings.ToUpper(m[1])
		} else if m := reRoutePath.FindStringSubmatch(line); m != nil {
			path = m[1]
		} else if m := reRouteNeeds.FindStringSubmatch(line); m != nil {
			routes[method+" "+path] = m[1]
		}
	}
	return routes, keys
}

func TestEveryRouteIsDeclaredAndEveryDeclarationMounted(t *testing.T) {
	declared, _ := manifestRoutes(t)
	var reg recordingRegistry
	if err := (&TunnelPlugin{handler: &Handler{}}).RegisterRoutes(&reg); err != nil {
		t.Fatal(err)
	}
	for route := range reg.mounted {
		if declared[route] == "" {
			t.Errorf("%s is mounted but plugin.yaml gives it no requires_permission", route)
		}
	}
	for route := range declared {
		if !reg.mounted[route] {
			t.Errorf("%s is declared in plugin.yaml but never mounted", route)
		}
	}
}

func TestPermissionKeysFollowTheGrammarAndMatchTheGoManifest(t *testing.T) {
	routes, keys := manifestRoutes(t)
	if len(keys) != len(manifest.AddsPerms) {
		t.Fatalf("plugin.yaml adds %v, main.go %d", keys, len(manifest.AddsPerms))
	}
	own := map[string]bool{}
	for i, k := range keys {
		own[k] = true
		if !rePermGrammar.MatchString(k) {
			t.Errorf("permission key %q breaks the grammar (no hyphens or colons)", k)
		}
		if manifest.AddsPerms[i].Key != k {
			t.Errorf("key %d: yaml %q, go %q", i, k, manifest.AddsPerms[i].Key)
		}
	}
	for route, key := range routes {
		if !own[key] {
			t.Errorf("%s is gated by %q, which the plugin does not add", route, key)
		}
	}
}

func TestMutatingRoutesAreNotGatedByTheViewKey(t *testing.T) {
	routes, _ := manifestRoutes(t)
	for route, key := range routes {
		if !strings.HasPrefix(route, "GET ") && key == "tunnel.view" {
			t.Errorf("%s changes state but only needs tunnel.view", route)
		}
	}
	if routes["DELETE /api/tunnel/tunnels/{id}"] != "tunnel.delete" || routes["POST /api/tunnel/sweep"] != "tunnel.delete" {
		t.Error("removing a tunnel and sweeping connectors must need tunnel.delete")
	}
}

func TestHostnameProviderDeclaresTheThreeRoutes(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)kind: hostname-provider\s+routes:\s+request: "([^"]+)"\s+status: "([^"]+)"\s+release: "([^"]+)"`)
	m := re.FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatal("plugin.yaml declares no hostname-provider capability")
	}
	routes, _ := manifestRoutes(t)
	for i, method := range []string{"POST", "GET", "DELETE"} {
		if routes[method+" "+m[i+1]] == "" {
			t.Errorf("%s %s is named by the capability but not declared", method, m[i+1])
		}
	}
}

func TestCLICommandsPointAtDeclaredRoutesWithTheirOwnKey(t *testing.T) {
	routes, _ := manifestRoutes(t)
	var reg fakeCLIRegistry
	if err := (&TunnelPlugin{}).RegisterCLI(&reg); err != nil {
		t.Fatal(err)
	}
	if reg.root == nil || reg.root.Name != "tunnel" {
		t.Fatalf("root = %+v", reg.root)
	}
	got := map[string]bool{}
	for _, c := range reg.commands {
		got[c.Path[0]] = true
		key, ok := routes[c.Method+" "+c.Route]
		if !ok {
			t.Errorf("tunnel %v calls %s %s, which plugin.yaml does not declare", c.Path, c.Method, c.Route)
		} else if key != c.Needs {
			t.Errorf("tunnel %v advertises %q but the route enforces %q", c.Path, c.Needs, key)
		}
		if !c.EnvScoped {
			t.Errorf("tunnel %v is not env scoped", c.Path)
		}
	}
	for _, want := range []string{"list", "create", "expose", "remove"} {
		if !got[want] {
			t.Errorf("no `tunnel %s` command", want)
		}
	}
	for _, c := range reg.commands {
		if c.Path[0] == "remove" && c.Risk != plugin.RiskIrreversible {
			t.Error("tunnel remove must be irreversible")
		}
	}
}

func TestTokenFileArchiveCarriesPathOwnerAndMode(t *testing.T) {
	buf, err := tarOfFile(FileSpec{Path: tokenPath, Body: []byte(secretValue), Mode: 0o400, UID: 65532})
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(buf)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
		if h.Uid != 65532 {
			t.Errorf("%s owned by %d", h.Name, h.Uid)
		}
		if h.Typeflag == tar.TypeReg {
			body, _ := io.ReadAll(tr)
			if h.Mode != 0o400 || !bytes.Equal(body, []byte(secretValue)) || h.Name != "run/mcharbor/token" {
				t.Errorf("file = %s mode %o body %q", h.Name, h.Mode, body)
			}
		}
	}
	if len(names) != 3 || names[0] != "run/" || names[1] != "run/mcharbor/" {
		t.Fatalf("parent directories must precede the file: %v", names)
	}
}
