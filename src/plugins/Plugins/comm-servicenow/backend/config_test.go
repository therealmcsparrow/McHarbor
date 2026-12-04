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
	return map[string]string{"instance_url": "https://acme.service-now.com", "username": "u", "password": "p"}
}

func with(extra map[string]string) map[string]string {
	m := base()
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestConfigRejectsBadInstanceURL(t *testing.T) {
	for _, u := range []string{
		"http://acme.service-now.com", "https://acme.service-now.com/path", "https://u:p@acme.service-now.com",
		"https://acme.service-now.com?x=1", "", "acme.service-now.com", "https://acme.service-now.com#f",
	} {
		_, err := parseConfig(with(map[string]string{"instance_url": u}))
		if err == nil || !errors.Is(err, incident.ErrOperatorMessage) {
			t.Errorf("instance_url %q: want operator error, got %v", u, err)
		}
	}
	if c, err := parseConfig(with(map[string]string{"instance_url": "https://acme.service-now.com/"})); err != nil || c.BaseURL != "https://acme.service-now.com" {
		t.Fatalf("trailing slash must be accepted: %v %v", c.BaseURL, err)
	}
}

func TestConfigRequiresCredentialsPerAuthType(t *testing.T) {
	if _, err := parseConfig(map[string]string{"instance_url": "https://a.service-now.com", "auth_type": "basic", "username": "u"}); err == nil {
		t.Error("basic without password must fail")
	}
	if _, err := parseConfig(map[string]string{"instance_url": "https://a.service-now.com", "auth_type": "oauth", "client_id": "c"}); err == nil {
		t.Error("oauth without secret must fail")
	}
	if _, err := parseConfig(with(map[string]string{"auth_type": "kerberos"})); err == nil {
		t.Error("unknown auth_type must fail")
	}
	if _, err := parseConfig(with(map[string]string{"mode": "queue"})); err == nil {
		t.Error("unknown mode must fail")
	}
}

func TestConfigDefaultsAndBounds(t *testing.T) {
	c := cfgMust(t, base())
	if c.Mode != "incident" || c.AuthType != "basic" || c.CloseCode != "Solution provided" || c.EventSource != "McHarbor" || !c.VerifySignature {
		t.Fatalf("defaults = %+v", c)
	}
	for _, v := range []string{"-1", "1441", "x"} {
		if _, err := parseConfig(with(map[string]string{"reopen_window_minutes": v})); err == nil {
			t.Errorf("reopen_window_minutes %q must fail", v)
		}
	}
	if _, err := parseConfig(with(map[string]string{"poll_interval_minutes": "61"})); err == nil {
		t.Error("poll_interval_minutes 61 must fail")
	}
}

func TestConfigCloseCodeCannotInjectQuery(t *testing.T) {
	if _, err := parseConfig(with(map[string]string{"close_code": "x^ORactive=true"})); err == nil {
		t.Fatal("a close_code carrying the query operator ^ must be refused")
	}
}

func TestConfigSeverityMap(t *testing.T) {
	c := cfgMust(t, with(map[string]string{"severity_map": `{"critical":{"impact":"1","urgency":"2"},"warning":{"severity":"3"}}`}))
	if got := c.Severity[incident.SeverityCritical]; got.Impact != "1" || got.Urgency != "2" || got.Severity != "1" {
		t.Fatalf("critical must merge over the default: %+v", got)
	}
	if got := c.Severity[incident.SeverityWarning]; got.Severity != "3" || got.Impact != "2" {
		t.Fatalf("warning = %+v", got)
	}
	for _, bad := range []string{`[1]`, `{"fatal":{"impact":"1"}}`, `{"critical":{"impact":"9"}}`, `{"critical":{"severity":"0"}}`, `{"critical":{"urgency":"x"}}`} {
		if _, err := parseConfig(with(map[string]string{"severity_map": bad})); err == nil {
			t.Errorf("severity_map %s must fail", bad)
		}
	}
}

func TestConfigVerifySignatureDefaultsOn(t *testing.T) {
	if !cfgMust(t, base()).VerifySignature {
		t.Fatal("verify_signature defaults to true")
	}
	if cfgMust(t, with(map[string]string{"verify_signature": "false"})).VerifySignature {
		t.Fatal("verify_signature=false must switch it off")
	}
}

func TestConfigErrorsNameFieldsNotSecrets(t *testing.T) {
	_, err := parseConfig(with(map[string]string{"severity_map": "{bad s3cretvalue"}))
	if err == nil || strings.Contains(err.Error(), "s3cretvalue") {
		t.Fatalf("config error must not echo operator input: %v", err)
	}
}

func TestConfigCloseCodeRefusesQueryEvaluation(t *testing.T) {
	for _, v := range []string{"x^NQy", "javascript:gs.log(1)", "JavaScript:x", " gs.print(1)", "a\nb"} {
		if _, err := parseConfig(with(map[string]string{"close_code": v})); err == nil {
			t.Errorf("close_code %q must be refused", v)
		}
	}
	if _, err := parseConfig(with(map[string]string{"close_code": "Solution provided"})); err != nil {
		t.Errorf("a plain choice value must pass: %v", err)
	}
}
