// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const sampleCompose = `services:
  web:
    image: nginx
    container_name: web1
    ports:
      - "8080:80"
      - "443"
    volumes:
      - ./data:/usr/share/nginx/html
      - ../shared:/shared:ro
      - cache:/cache
      - /srv/abs:/abs
      - type: bind
        source: ./conf
        target: /etc/nginx/conf.d
    env_file:
      - .env
      - ../../secrets.env
  db:
    image: postgres
    privileged: true
    network_mode: host
    build: ./db
volumes:
  cache: {}
`

func codes(f []Finding) map[string]int {
	out := map[string]int{}
	for _, x := range f {
		out[x.Code]++
	}
	return out
}

// TestAnalyzeComposeNamesEveryRisk: each risky field is named as a finding, never dropped.
func TestAnalyzeComposeNamesEveryRisk(t *testing.T) {
	a := analyzeCompose(sampleCompose, analyzeInput{OriginalDir: "/opt/stacks/web", Project: "web", Name: "web"})
	got := codes(a.Findings)
	for _, want := range []string{"container_name", "host_port", "privileged", "host_network", "env_file_outside", "build_context", "relative_bind"} {
		if got[want] == 0 {
			t.Fatalf("finding %s missing: %v", want, a.Findings)
		}
	}
	if got["host_port"] != 1 {
		t.Fatalf("only a published host port is a finding: %v", a.Findings)
	}
	if got["named_volume_prefix"] != 0 {
		t.Fatalf("keeping the project name must not warn about volume prefixes: %v", a.Findings)
	}
	if len(a.Mounts) != 3 {
		t.Fatalf("three relative binds expected, got %+v", a.Mounts)
	}
	if a.Mounts[0].HostPath != "/opt/stacks/web/data" || a.Mounts[1].HostPath != "/opt/stacks/shared" {
		t.Fatalf("host paths resolve against the original folder: %+v", a.Mounts)
	}
}

// TestAnalyzeComposeWarnsWhenARenameMovesNamedVolumes: renaming changes <project>_volume.
func TestAnalyzeComposeWarnsWhenARenameMovesNamedVolumes(t *testing.T) {
	a := analyzeCompose(sampleCompose, analyzeInput{OriginalDir: "/opt/stacks/web", Project: "web", Name: "web2"})
	if codes(a.Findings)["named_volume_prefix"] != 1 {
		t.Fatalf("a rename must warn once about named volumes: %v", a.Findings)
	}
}

// TestAnalyzeComposeRefusesGarbage: an unreadable file is a blocking finding, not a crash.
func TestAnalyzeComposeRefusesGarbage(t *testing.T) {
	for _, bad := range []string{"services: [", "just a string", "services: 3"} {
		a := analyzeCompose(bad, analyzeInput{Name: "x", Project: "x"})
		if codes(a.Findings)["invalid_compose"] != 1 {
			t.Fatalf("%q must be a blocking invalid_compose finding: %v", bad, a.Findings)
		}
	}
}

// TestRewriteBindsPointsKeptMountsAtTheOriginalFolder: a kept mount becomes absolute, every other
// mount and the rest of the file stay as written.
func TestRewriteBindsPointsKeptMountsAtTheOriginalFolder(t *testing.T) {
	a := analyzeCompose(sampleCompose, analyzeInput{OriginalDir: "/opt/stacks/web", Project: "web", Name: "web"})
	choices := map[string]string{a.Mounts[0].ID: MountKeep, a.Mounts[1].ID: MountFresh, a.Mounts[2].ID: MountKeep}
	out, err := rewriteBinds(sampleCompose, "/opt/stacks/web", a.Mounts, choices)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/opt/stacks/web/data:/usr/share/nginx/html") {
		t.Fatalf("kept short bind not rewritten:\n%s", out)
	}
	if !strings.Contains(out, "../shared:/shared:ro") {
		t.Fatalf("fresh bind must stay relative:\n%s", out)
	}
	if !strings.Contains(out, "source: /opt/stacks/web/conf") {
		t.Fatalf("kept long bind not rewritten:\n%s", out)
	}
	if !strings.Contains(out, "cache:/cache") || !strings.Contains(out, "/srv/abs:/abs") {
		t.Fatalf("other mounts changed:\n%s", out)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("rewritten file must stay valid YAML: %v", err)
	}
}

// TestMergeComposeAppliesOverridesInOrder: maps merge, scalars are replaced, lists are appended
// without duplicates, the way compose combines -f files.
func TestMergeComposeAppliesOverridesInOrder(t *testing.T) {
	base := "services:\n  web:\n    image: nginx:1\n    ports: [\"80:80\"]\n    environment:\n      A: \"1\"\n"
	over := "services:\n  web:\n    image: nginx:2\n    ports: [\"80:80\", \"443:443\"]\n    environment:\n      B: \"2\"\n  worker:\n    image: busybox\n"
	out, err := mergeCompose(base, []string{over})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services map[string]struct {
			Image       string            `yaml:"image"`
			Ports       []string          `yaml:"ports"`
			Environment map[string]string `yaml:"environment"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	web := doc.Services["web"]
	if web.Image != "nginx:2" || len(web.Ports) != 2 || web.Environment["A"] != "1" || web.Environment["B"] != "2" {
		t.Fatalf("merge wrong: %+v", web)
	}
	if _, ok := doc.Services["worker"]; !ok {
		t.Fatal("a service only the override has must be added")
	}
}
