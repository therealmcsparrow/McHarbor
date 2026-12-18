// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"testing"
)

func TestBuildUpdateBodyCarriesTheFlagAndDropsServerFields(t *testing.T) {
	stored := []byte(`{"id":"d1","name":"app","repoUrl":"https://x/y.git","ref":"main","push":true,"platforms":["linux/amd64"],
		"redeployStacks":false,"webhookConfigured":true,"createdBy":"admin","lastStatus":"succeeded"}`)
	out, err := buildUpdateBody(stored, map[string]any{"redeployStacks": true})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got["redeployStacks"] != true || got["name"] != "app" || got["push"] != true {
		t.Fatalf("body = %v", got)
	}
	for _, k := range []string{"id", "webhookConfigured", "createdBy", "lastStatus"} {
		if _, ok := got[k]; ok {
			t.Errorf("server-owned field %q was sent back", k)
		}
	}
	if _, err := buildUpdateBody([]byte("nope"), map[string]any{"redeployStacks": true}); err == nil {
		t.Fatal("an unreadable definition must be an error")
	}
}

func TestRedeploySummaryCountsEachStatus(t *testing.T) {
	var outcomes any
	if err := json.Unmarshal([]byte(`[{"stack":"web","status":"redeployed"},{"stack":"api","status":"skipped","reason":"creator_unavailable"},
		{"stack":"db","status":"redeployed"},{"stack":"q","status":"failed","reason":"compose up failed"}]`), &outcomes); err != nil {
		t.Fatal(err)
	}
	if got := redeploySummary(outcomes); got != "2 redeployed, 1 skipped, 1 failed" {
		t.Fatalf("summary = %q", got)
	}
	for _, empty := range []any{nil, []any{}, "x"} {
		if got := redeploySummary(empty); got != "" {
			t.Fatalf("summary of %v = %q, want empty", empty, got)
		}
	}
}

// TestBuildHistoryShowsBothSBOMFormats guards GIT-12b on the CLI: history names the stored
// CycloneDX and SPDX document of each run.
func TestBuildHistoryShowsBothSBOMFormats(t *testing.T) {
	paths := map[string]string{}
	for _, c := range buildRunColumns {
		paths[c.Header] = c.Path
	}
	if paths["SBOM"] != "sbomId" || paths["SPDX"] != "spdxSbomId" {
		t.Fatalf("history columns %v, want SBOM=sbomId and SPDX=spdxSbomId", paths)
	}
}

// TestBuildPlatformsTakesACommaList guards GIT-3 on the CLI: --platforms a,b replaces the
// definition's platforms with both, trimmed, and the list shows them.
func TestBuildPlatformsTakesACommaList(t *testing.T) {
	platforms, err := parseBuildPlatforms([]string{" linux/amd64", "linux/arm64 ", ""})
	if err != nil {
		t.Fatal(err)
	}
	stored := []byte(`{"name":"app","push":true,"platforms":["linux/amd64"],"redeployStacks":true}`)
	out, err := buildUpdateBody(stored, map[string]any{"platforms": platforms})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Platforms      []string `json:"platforms"`
		RedeployStacks bool     `json:"redeployStacks"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Platforms) != 2 || got.Platforms[0] != "linux/amd64" || got.Platforms[1] != "linux/arm64" || !got.RedeployStacks {
		t.Fatalf("body = %s", out)
	}
	if _, err := parseBuildPlatforms([]string{"linux"}); err == nil {
		t.Fatal("a platform without an architecture must be a usage error")
	}
	found := false
	for _, c := range buildListColumns {
		found = found || (c.Header == "PLATFORMS" && c.Path == "platforms")
	}
	if !found {
		t.Fatal("build list must show PLATFORMS")
	}
}

// TestBuildSetBuilderValidatesAndRidesTheUpdateBody: --builder takes dockerfile, railpack or
// nixpacks (anything else is a usage error before the round trip), the stored builder survives an
// unrelated update, and the list shows a BUILDER column.
func TestBuildSetBuilderValidatesAndRidesTheUpdateBody(t *testing.T) {
	for _, ok := range []string{"dockerfile", "railpack", " nixpacks "} {
		if _, err := parseBuilder(ok); err != nil {
			t.Fatalf("%q: %v", ok, err)
		}
	}
	if _, err := parseBuilder("pack"); err == nil {
		t.Fatal("an unknown builder must be a usage error")
	}
	stored := []byte(`{"name":"app","builder":"nixpacks","planNetwork":true,"push":true}`)
	out, err := buildUpdateBody(stored, map[string]any{"redeployStacks": true})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil || got["builder"] != "nixpacks" || got["planNetwork"] != true {
		t.Fatalf("an unrelated update dropped the builder: %s %v", out, err)
	}
	if out, err = buildUpdateBody(stored, map[string]any{"builder": "railpack"}); err != nil || !json.Valid(out) {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &got); err != nil || got["builder"] != "railpack" {
		t.Fatalf("the change did not win: %s", out)
	}
	found := false
	for _, c := range buildListColumns {
		found = found || (c.Header == "BUILDER" && c.Path == "builder")
	}
	if !found {
		t.Fatal("build list must show BUILDER")
	}
}
