// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"testing"
)

func TestEnvironmentRuntimeDecodesAndProjects(t *testing.T) {
	var e envRow
	if err := json.Unmarshal([]byte(`{"name":"pod1","connectionType":"socket","isActive":true,"runtime":"podman","runtimeRootless":true}`), &e); err != nil {
		t.Fatal(err)
	}
	snap := &Snapshot{Environments: []envRow{e, {Name: "old", Connection: "socket"}}}
	assertProjectsCatalogColumns(t, snap, srcEnvironments)
	rows := projectSource(snap, srcEnvironments, 10).([]map[string]any)
	if rows[0]["runtime"] != "podman" || rows[1]["runtime"] != "docker" {
		t.Fatalf("runtime column = %v / %v", rows[0]["runtime"], rows[1]["runtime"])
	}
}

func TestEnvironmentTableNamesThePodmanEngine(t *testing.T) {
	v := "5.4.1"
	snap := &Snapshot{Environments: []envRow{
		{Name: "pod1", Connection: "socket", IsActive: true, DockerVersion: &v, Runtime: "podman", RuntimeRootless: true},
		{Name: "dock", Connection: "socket", IsActive: true, DockerVersion: &v},
	}}
	b := environmentTable(snap)
	if got := b.Rows[0][3].Text; got != "Podman 5.4.1 (rootless)" {
		t.Fatalf("podman engine cell = %q", got)
	}
	if got := b.Rows[1][3].Text; got != "5.4.1" {
		t.Fatalf("docker engine cell = %q", got)
	}
}
