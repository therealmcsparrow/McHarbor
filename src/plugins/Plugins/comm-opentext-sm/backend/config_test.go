// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"strings"
	"testing"
)

func base() map[string]string {
	return map[string]string{
		"instance_url": "https://smax.example.com", "tenant_id": "100000002", "username": "u", "password": "p",
		"external_system": "McHarbor", "service_id": "11639", "completion_code": "NoFaultFound",
	}
}

func TestParseConfigRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"plain http":      {"instance_url": "http://smax.example.com"},
		"credentials":     {"instance_url": "https://u:p@smax.example.com"},
		"path":            {"instance_url": "https://smax.example.com/saw"},
		"query":           {"instance_url": "https://smax.example.com?x=1"},
		"tenant letters":  {"tenant_id": "10a"},
		"missing user":    {"username": ""},
		"multiline pw":    {"password": "a\nb"},
		"service letters": {"service_id": "svc"},
		"group letters":   {"default_assignment_group": "ops"},
		"phase":           {"resolve_phase": "Done"},
		"poll range":      {"poll_interval_minutes": "61"},
		"lookback range":  {"dedup_lookback_hours": "169"},
		"severity json":   {"severity_map": "nope"},
		"severity enum":   {"severity_map": `{"critical":{"ImpactScope":"Huge","Urgency":"NoDisruption"}}`},
		"severity key":    {"severity_map": `{"p1":{"ImpactScope":"Enterprise","Urgency":"NoDisruption"}}`},
		"system newline":  {"external_system": "a\nb"},
	}
	for name, over := range cases {
		raw := base()
		for k, v := range over {
			raw[k] = v
		}
		_, err := parseConfig(raw)
		if err == nil || !isOperator(err) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := parseConfig(base()); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestParseConfigErrorNeverEchoesPassword(t *testing.T) {
	raw := base()
	raw["password"] = "hunter2\nx"
	_, err := parseConfig(raw)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("got %v", err)
	}
}
