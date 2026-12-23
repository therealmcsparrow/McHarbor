// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"
)

type yamlManifest struct {
	Version     string   `yaml:"version"`
	Mcharbor    string   `yaml:"mcharbor"`
	Permissions []string `yaml:"permissions"`
	AddsPerms   []struct {
		Key   string `yaml:"key"`
		Scope string `yaml:"scope"`
	} `yaml:"adds_permissions"`
	Contributes struct {
		Routes []struct {
			Method        string `yaml:"method"`
			Path          string `yaml:"path"`
			Requires      string `yaml:"requires_permission"`
			AuditRequired *bool  `yaml:"audit_required"`
			AuditAction   string `yaml:"audit_action"`
			AuditEntity   string `yaml:"audit_entity_type"`
			AuditSeverity string `yaml:"audit_severity"`
		} `yaml:"routes"`
	} `yaml:"contributes"`
}

func readManifest(t *testing.T) yamlManifest {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var m yamlManifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// wantGate is the design's permission table; a route that moves to a weaker
// key, or loses its key, fails here before the host would mount it ungated.
var wantGate = map[string]string{
	"GET /api/podman/status":                    "podman.pods.view",
	"GET /api/podman/pods":                      "podman.pods.view",
	"GET /api/podman/pods/{id}":                 "podman.pods.view",
	"GET /api/podman/kube/generate/{name}":      "podman.pods.view",
	"POST /api/podman/pods/{id}/{action}":       "podman.pods.manage",
	"DELETE /api/podman/pods/{id}":              "podman.pods.delete",
	"POST /api/podman/kube/play":                "podman.kube.manage",
	"POST /api/podman/kube/down":                "podman.kube.delete",
	"GET /api/podman/quadlets":                  "podman.pods.view",
	"GET /api/podman/quadlets/{name}":           "podman.quadlets.manage",
	"PUT /api/podman/quadlets/{name}":           "podman.quadlets.manage",
	"DELETE /api/podman/quadlets/{name}":        "podman.quadlets.manage",
	"POST /api/podman/quadlets/{name}/{action}": "podman.quadlets.manage",
	"GET /api/podman/data-root":                 "podman.pods.view",
	"POST /api/podman/data-root/stop":           "podman.pods.manage",
	"POST /api/podman/data-root/repoint":        "podman.kube.manage",
	"POST /api/podman/data-root/start":          "podman.pods.manage",
	"GET /api/podman/data-root/health":          "podman.pods.view",
}

// revealsSecrets are the reads security-patterns rule 8 holds to a warning audit row.
var revealsSecrets = map[string]bool{"GET /api/podman/quadlets/{name}": true}

// warnsOnAudit are the mutations security-patterns rule 8 holds to a warning row: a repoint
// rewrites where a workload keeps its data.
var warnsOnAudit = map[string]bool{"POST /api/podman/data-root/repoint": true}

func TestEveryRouteIsDeclaredWithItsGateAndAudit(t *testing.T) {
	m := readManifest(t)
	reg := &testRegistry{r: chi.NewRouter()}
	if err := Plugin.RegisterRoutes(reg); err != nil {
		t.Fatal(err)
	}
	if len(reg.routes) != len(wantGate) {
		t.Fatalf("registered %v, the gate table has %d", reg.routes, len(wantGate))
	}
	declared := map[string]bool{}
	for _, rt := range m.Contributes.Routes {
		key := rt.Method + " " + rt.Path
		declared[key] = true
		if want, ok := wantGate[key]; !ok || rt.Requires != want {
			t.Errorf("%s: requires_permission %q, want %q", key, rt.Requires, want)
		}
		mutating := rt.Method != http.MethodGet
		if mutating && (rt.AuditAction == "" || rt.AuditEntity == "" || rt.AuditRequired == nil || !*rt.AuditRequired) {
			t.Errorf("%s: a mutating route needs audit_required, audit_action and audit_entity_type", key)
		}
		if warnsOnAudit[key] && rt.AuditSeverity != "warning" {
			t.Errorf("%s: audit_severity %q, want warning", key, rt.AuditSeverity)
		}
		if revealsSecrets[key] && (rt.AuditRequired == nil || !*rt.AuditRequired || rt.AuditAction == "" || rt.AuditSeverity != "warning") {
			t.Errorf("%s reveals a unit's secrets: it needs audit_required, audit_action and audit_severity warning", key)
		}
	}
	for _, r := range reg.routes {
		if !declared[r] {
			t.Errorf("%s is registered but not declared: the host would mount it with no permission", r)
		}
	}
}

func TestPermissionsAgreeAndAreEnvironmentScoped(t *testing.T) {
	m := readManifest(t)
	var yamlKeys, goKeys []string
	for _, p := range m.AddsPerms {
		yamlKeys = append(yamlKeys, p.Key)
		if p.Scope != "env" {
			t.Errorf("%s: scope %q, want env", p.Key, p.Scope)
		}
	}
	for _, p := range manifest.AddsPerms {
		goKeys = append(goKeys, p.Key)
		if p.Scope != "env" {
			t.Errorf("Go %s: scope %q, want env", p.Key, p.Scope)
		}
	}
	slices.Sort(yamlKeys)
	slices.Sort(goKeys)
	if !slices.Equal(yamlKeys, goKeys) {
		t.Fatalf("plugin.yaml %v and main.go %v disagree", yamlKeys, goKeys)
	}
	for _, want := range wantGate {
		if !slices.Contains(yamlKeys, want) {
			t.Errorf("%s gates a route but is not in adds_permissions", want)
		}
	}
}

func TestVersionAgreesAcrossManifestAndSymbol(t *testing.T) {
	m := readManifest(t)
	if m.Version != "2026.12.06-rc.1" || manifest.Version != m.Version {
		t.Fatalf("plugin.yaml %q, main.go %q", m.Version, manifest.Version)
	}
	if m.Mcharbor != ">=2026.12.03-rc.1" {
		t.Fatalf("mcharbor floor %q", m.Mcharbor)
	}
	for _, tok := range []string{"docker.socket.read", "docker.socket.write"} {
		if !slices.Contains(m.Permissions, tok) {
			t.Errorf("manifest lacks %s; the host hands out no pool without it", tok)
		}
	}
}

// capabilityManifest is the slice of plugin.yaml the data-root declarations live in.
type capabilityManifest struct {
	Consumes    []string `yaml:"consumes_permissions"`
	Contributes struct {
		Routes []struct {
			Method string `yaml:"method"`
			Path   string `yaml:"path"`
			Public bool   `yaml:"public"`
		} `yaml:"routes"`
		Capabilities []struct {
			Kind     string            `yaml:"kind"`
			Mode     string            `yaml:"mode"`
			I18nNS   string            `yaml:"i18n_ns"`
			LabelKey string            `yaml:"label_key"`
			Routes   map[string]string `yaml:"routes"`
			Events   []string          `yaml:"events"`
		} `yaml:"capabilities"`
	} `yaml:"contributes"`
}

func TestDataRootParticipantIsDeclared(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var m capabilityManifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Consumes, permDataRootMove) {
		t.Errorf("consumes_permissions lacks %s: %v", permDataRootMove, m.Consumes)
	}
	declared := map[string]bool{}
	for _, rt := range m.Contributes.Routes {
		if !rt.Public {
			declared[rt.Method+" "+rt.Path] = true
		}
	}
	want := map[string]string{
		"list": "GET " + dataRootPath, "stop": "POST " + dataRootPath + "/stop",
		"repoint": "POST " + dataRootPath + "/repoint", "start": "POST " + dataRootPath + "/start",
		"health": "GET " + dataRootPath + "/health",
	}
	var participant, hooks bool
	for _, c := range m.Contributes.Capabilities {
		switch c.Kind {
		case "data-root-participant":
			participant = true
			if c.Mode != "lifecycle" || c.I18nNS != "podman" || c.LabelKey == "" || len(c.Routes) != len(want) {
				t.Errorf("participant %+v", c)
			}
			for k, route := range want {
				if _, path, _ := strings.Cut(route, " "); c.Routes[k] != path || !declared[route] {
					t.Errorf("routes.%s = %q, want the declared %q", k, c.Routes[k], route)
				}
			}
		case "hook-subscriber":
			hooks = slices.Contains(c.Events, eventDataRootChanged)
		}
	}
	if !participant || !hooks {
		t.Fatalf("participant %v, hook-subscriber for %s %v", participant, eventDataRootChanged, hooks)
	}
}
