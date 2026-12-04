// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func base() map[string]string {
	return map[string]string{"instance_url": "https://td.example", "login_name": "mcharbor-api", "application_token": "tok"}
}

func TestParseConfigURLRules(t *testing.T) {
	cfg := base()
	cfg["instance_url"] = "https://td.example/tas/"
	c, err := parseConfig(cfg)
	if err != nil || c.api("/incidents") != "https://td.example/tas/api/incidents" {
		t.Fatalf("api url = %q err=%v", c.api("/incidents"), err)
	}
	for _, bad := range []string{"http://td.example", "td.example", "https://u:p@td.example", "https://td.example?x=1", "https://td.example#f", ""} {
		cfg["instance_url"] = bad
		if _, err := parseConfig(cfg); err == nil || !strings.Contains(err.Error(), incident.ErrOperatorMessage.Error()) {
			t.Errorf("%q must be an operator error, got %v", bad, err)
		}
	}
}

func TestParseConfigValidation(t *testing.T) {
	cases := map[string]map[string]string{
		"missing token":     {"application_token": ""},
		"multiline token":   {"application_token": "a\nb"},
		"missing login":     {"login_name": " "},
		"bad email":         {"caller_email": "not-an-email"},
		"bad group":         {"default_assignment_group": "ops"},
		"reopen too big":    {"reopen_window_minutes": "1441"},
		"poll too big":      {"poll_interval_minutes": "61"},
		"severity not json": {"severity_map": "{"},
		"severity bad key":  {"severity_map": `{"fatal":{"impact":"x"}}`},
		"name too long":     {"closure_code": strings.Repeat("x", 101)},
		"bad bool":          {"update_on_repeat": "maybe"},
	}
	for name, patch := range cases {
		cfg := base()
		for k, v := range patch {
			cfg[k] = v
		}
		if _, err := parseConfig(cfg); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	cfg := base()
	cfg["default_assignment_group"] = "6a1e2d3c-0000-4000-8000-0123456789ab"
	cfg["caller_email"] = "noc@example.org"
	cfg["severity_map"] = `{"critical":{"impact":"Organisation","urgency":"High","priority":"P1"}}`
	c, err := parseConfig(cfg)
	if err != nil || c.Levels[incident.SeverityCritical].Impact != "Organisation" || !c.Invisible || c.CallerName != "McHarbor" {
		t.Fatalf("cfg=%+v err=%v", c, err)
	}
}
