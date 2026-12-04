// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func base() map[string]string {
	return map[string]string{"instance_url": "https://acme.freshservice.com", "api_key": "k", "requester_email": "a@b.test"}
}

func TestParseConfigRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"http":               {"instance_url": "http://acme.freshservice.com"},
		"bad email":          {"requester_email": "not an email"},
		"no key":             {"api_key": ""},
		"bad corr mode":      {"correlation_mode": "bogus"},
		"field name":         {"correlation_mode": "custom_field", "correlation_field": "Bad-Name"},
		"field missing":      {"correlation_mode": "custom_field"},
		"resolve status":     {"resolve_fields": `{"status":5}`},
		"resolve tags":       {"resolve_fields": `{"tags":["x"]}`},
		"resolve id":         {"resolve_fields": `{"id":1}`},
		"resolve not obj":    {"resolve_fields": `[1]`},
		"ack not number":     {"ack_status_ids": "6,x"},
		"group not number":   {"default_assignment_group": "ops"},
		"severity key":       {"severity_map": `{"fatal":{"priority":1,"urgency":1,"impact":1}}`},
		"severity range":     {"severity_map": `{"critical":{"priority":9,"urgency":1,"impact":1}}`},
		"credentials in url": {"instance_url": "https://u:p@acme.freshservice.com"},
	}
	for name, over := range cases {
		raw := base()
		for k, v := range over {
			raw[k] = v
		}
		_, err := parseConfig(raw)
		if !errors.Is(err, incident.ErrOperatorMessage) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestParseConfigDefaults(t *testing.T) {
	cfg, err := parseConfig(base())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CorrelationMode != "tag" || cfg.SourceID != 2 || cfg.Severity[incident.SeverityCritical].Priority != 4 {
		t.Fatalf("%+v", cfg)
	}
	raw := base()
	raw["ack_status_ids"] = "6, 7"
	raw["cancel_status_ids"] = "9"
	raw["severity_map"] = `{"warning":{"priority":2,"urgency":2,"impact":1}}`
	cfg, err = parseConfig(raw)
	if err != nil || !cfg.AckStatus[6] || !cfg.AckStatus[7] || !cfg.CancelStatus[9] || cfg.Severity[incident.SeverityWarning].Priority != 2 || cfg.Severity[incident.SeverityCritical].Priority != 4 {
		t.Fatalf("%+v %v", cfg, err)
	}
	if strings.Contains(cfg.BaseURL, "//acme.freshservice.com/") {
		t.Fatalf("trailing slash kept: %s", cfg.BaseURL)
	}
}
