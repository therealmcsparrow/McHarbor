// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type manifestRoute struct {
	method, path, needs, auditAction, severity string
	auditRequired                              bool
}

var (
	reRouteAudit    = regexp.MustCompile(`^\s+audit_action:\s*"([^"]*)"\s*$`)
	reRouteSeverity = regexp.MustCompile(`^\s+audit_severity:\s*"([^"]*)"\s*$`)
	reRouteRequired = regexp.MustCompile(`^\s+audit_required:\s*(true|false)\s*$`)
	reMigration     = regexp.MustCompile(`^\s+-\s+"(migrations/[^"]+)"\s*$`)
	reAddedKey      = regexp.MustCompile(`^\s+-\s+key:\s*"([^"]+)"\s*$`)
	reVersion       = regexp.MustCompile(`(?m)^version:\s*"([^"]+)"`)
)

func readManifest(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// manifestRoutes reads contributes.routes with each route's audit fields.
func manifestRoutes(t *testing.T) map[string]manifestRoute {
	t.Helper()
	out := map[string]manifestRoute{}
	in := false
	var cur *manifestRoute
	flush := func() {
		if cur != nil && cur.method != "" {
			out[cur.method+" "+cur.path] = *cur
		}
		cur = nil
	}
	for _, line := range strings.Split(readManifest(t), "\n") {
		if m := reSection.FindStringSubmatch(line); m != nil {
			flush()
			in = m[1] == "routes"
			continue
		}
		if !in {
			continue
		}
		switch {
		case reRouteMethod.MatchString(line):
			flush()
			cur = &manifestRoute{method: strings.ToUpper(reRouteMethod.FindStringSubmatch(line)[1])}
		case cur == nil:
		case reRoutePath.MatchString(line):
			cur.path = reRoutePath.FindStringSubmatch(line)[1]
		case reRouteNeeds.MatchString(line):
			cur.needs = reRouteNeeds.FindStringSubmatch(line)[1]
		case reRouteAudit.MatchString(line):
			cur.auditAction = reRouteAudit.FindStringSubmatch(line)[1]
		case reRouteSeverity.MatchString(line):
			cur.severity = reRouteSeverity.FindStringSubmatch(line)[1]
		case reRouteRequired.MatchString(line):
			cur.auditRequired = reRouteRequired.FindStringSubmatch(line)[1] == "true"
		}
	}
	flush()
	return out
}

func TestManifestRoutesAreMountedAndOwned(t *testing.T) {
	declared := manifestRoutes(t)
	reg := &fakeRouteRegistry{}
	if err := (&IngressPlugin{handler: &Handler{}}).RegisterRoutes(reg); err != nil {
		t.Fatal(err)
	}
	for key := range reg.mounted {
		if _, ok := declared[key]; !ok {
			t.Errorf("%s is mounted but not declared, so it would get no permission middleware", key)
		}
	}
	owned := map[string]bool{}
	for _, p := range manifest.AddsPerms {
		owned[p.Key] = true
	}
	for key, r := range declared {
		if !reg.mounted[key] {
			t.Errorf("%s is declared but not mounted", key)
		}
		if !owned[r.needs] {
			t.Errorf("%s needs %q, which the plugin does not add", key, r.needs)
		}
		if r.method != "GET" && (!r.auditRequired || r.auditAction == "") {
			t.Errorf("%s mutates without an audit_action", key)
		}
	}
	want := map[string][3]string{
		"GET /api/ingress/waf":                                  {"ingress.waf.view", "", ""},
		"GET /api/ingress/waf/events":                           {"ingress.waf.view", "", ""},
		"PUT /api/ingress/waf":                                  {"ingress.waf.manage", "plugin.ingress.waf.settings_changed", ""},
		"PUT /api/ingress/routes/{id}/waf":                      {"ingress.waf.manage", "plugin.ingress.waf.mode_changed", "warning"},
		"POST /api/ingress/routes/{id}/waf/exclusions":          {"ingress.waf.manage", "plugin.ingress.waf.exclusion_added", "warning"},
		"DELETE /api/ingress/routes/{id}/waf/exclusions/{exId}": {"ingress.waf.manage", "plugin.ingress.waf.exclusion_removed", "warning"},
	}
	for key, w := range want {
		r, ok := declared[key]
		if !ok || r.needs != w[0] || r.auditAction != w[1] || r.severity != w[2] {
			t.Errorf("%s = %+v, want needs %q audit %q severity %q", key, r, w[0], w[1], w[2])
		}
	}
}

func TestManifestKeysVersionAndMigrationsAgreeWithTheCode(t *testing.T) {
	text := readManifest(t)
	var yamlKeys, goKeys []string
	var listed []string
	for _, line := range strings.Split(text, "\n") {
		if m := reAddedKey.FindStringSubmatch(line); m != nil {
			yamlKeys = append(yamlKeys, m[1])
		}
		if m := reMigration.FindStringSubmatch(line); m != nil {
			listed = append(listed, m[1])
		}
	}
	for _, p := range manifest.AddsPerms {
		goKeys = append(goKeys, p.Key)
	}
	sort.Strings(yamlKeys)
	sort.Strings(goKeys)
	if strings.Join(yamlKeys, ",") != strings.Join(goKeys, ",") {
		t.Fatalf("plugin.yaml keys %v, main.go keys %v", yamlKeys, goKeys)
	}
	if m := reVersion.FindStringSubmatch(text); m == nil || m[1] != manifest.Version {
		t.Fatalf("plugin.yaml version %v, main.go %q", m, manifest.Version)
	}
	files, err := filepath.Glob("../migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var onDisk []string
	for _, f := range files {
		onDisk = append(onDisk, "migrations/"+filepath.Base(f))
	}
	sort.Strings(onDisk)
	sort.Strings(listed)
	// The installer runs the whole folder whatever the list says; the list is kept complete so it
	// documents the schema honestly.
	if strings.Join(listed, ",") != strings.Join(onDisk, ",") {
		t.Fatalf("plugin.yaml lists %v, the folder holds %v", listed, onDisk)
	}
}
