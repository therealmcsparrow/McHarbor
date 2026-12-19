// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestOverridesFileShape: Loki's runtime config takes a top-level overrides map keyed by
// tenant, each with retention_period; retention is written in hours, a multiple of the 24 h
// index period the compactor needs.
func TestOverridesFileShape(t *testing.T) {
	out, err := renderOverrides([]Tenant{
		{EnvironmentID: "envb", RetentionDays: 7, IngestRateMB: 2},
		{EnvironmentID: "enva", RetentionDays: 400, IngestRateMB: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]map[string]map[string]any
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("overrides are not YAML: %v\n%s", err, out)
	}
	if len(doc) != 1 || doc["overrides"] == nil {
		t.Fatalf("want one top-level overrides key, got %v", doc)
	}
	if got := doc["overrides"]["envb"]["retention_period"]; got != "168h" {
		t.Errorf("envb retention_period = %v, want 168h", got)
	}
	if got := doc["overrides"]["enva"]["retention_period"]; got != "9600h" {
		t.Errorf("enva retention_period = %v, want 9600h", got)
	}
	if got := doc["overrides"]["envb"]["ingestion_rate_mb"]; got != 2 {
		t.Errorf("envb ingestion_rate_mb = %v", got)
	}
	if strings.Index(out, "enva") > strings.Index(out, "envb") {
		t.Error("tenants must be written in a stable order")
	}
	empty, err := renderOverrides(nil)
	if err != nil || strings.TrimSpace(empty) != "overrides: {}" {
		t.Fatalf("no tenants must still be a valid file, got %q %v", empty, err)
	}
}

// TestRetentionBounds: 1 to 400 days and 1 to 100 MB/s, refused outside, also in the file writer.
func TestRetentionBounds(t *testing.T) {
	for _, c := range []struct {
		days, mb int
		ok       bool
	}{{1, 1, true}, {400, 100, true}, {30, 4, true}, {0, 4, false}, {401, 4, false}, {30, 0, false}, {30, 101, false}, {-1, 4, false}} {
		err := validRetention(c.days, c.mb)
		if (err == nil) != c.ok {
			t.Errorf("%d days %d MB/s: err %v, want ok=%v", c.days, c.mb, err, c.ok)
		}
		if _, ferr := renderOverrides([]Tenant{{EnvironmentID: "enva", RetentionDays: c.days, IngestRateMB: c.mb}}); (ferr == nil) != c.ok {
			t.Errorf("file writer for %d days: err %v", c.days, ferr)
		}
	}
	if _, err := renderOverrides([]Tenant{{EnvironmentID: "bad tenant", RetentionDays: 30, IngestRateMB: 4}}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("a malformed tenant must be refused, got %v", err)
	}
}

// TestLokiConfigEnablesRetention: the compactor deletes, needs its delete-request store, and
// Loki rereads the overrides file it is given.
func TestLokiConfigEnablesRetention(t *testing.T) {
	var cfg map[string]any
	if err := yaml.Unmarshal([]byte(renderLokiConfig()), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["auth_enabled"] != true {
		t.Error("multi-tenancy must stay on: tenants are environments")
	}
	compactor := cfg["compactor"].(map[string]any)
	if compactor["retention_enabled"] != true || compactor["delete_request_store"] != "filesystem" {
		t.Errorf("compactor = %v", compactor)
	}
	rc := cfg["runtime_config"].(map[string]any)
	if rc["file"] != lokiOverridesPath || rc["period"] != runtimeConfigPeriod {
		t.Errorf("runtime_config = %v", rc)
	}
}
