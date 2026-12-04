// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// sevFields is the impact and urgency pair one McHarbor severity maps to; Priority is left to the
// tenant's matrix, so it is never sent.
type sevFields struct {
	ImpactScope string `json:"ImpactScope"`
	Urgency     string `json:"Urgency"`
}

// smConfig is the validated channel configuration; every call parses it afresh because the host
// passes the raw map and an operator may have edited the channel in between.
type smConfig struct {
	BaseURL        string
	TenantID       string
	Username       string
	Password       string
	ExternalSystem string
	ServiceID      string
	GroupID        string
	CompletionCode string
	ResolvePhase   string
	WebhookSecret  string
	LookbackHours  int
	Severity       map[incident.Severity]sevFields
}

var defaultSeverity = map[incident.Severity]sevFields{
	incident.SeverityCritical: {ImpactScope: "MultipleUsers", Urgency: "TotalLossOfService"},
	incident.SeverityWarning:  {ImpactScope: "SingleUser", Urgency: "SevereDisruption"},
	incident.SeverityInfo:     {ImpactScope: "SingleUser", Urgency: "NoDisruption"},
}

var (
	validImpact  = map[string]bool{"SingleUser": true, "MultipleUsers": true, "SiteOrDepartment": true, "Enterprise": true}
	validUrgency = map[string]bool{"NoDisruption": true, "SlightDisruption": true, "SevereDisruption": true, "TotalLossOfService": true}
	digits       = regexp.MustCompile(`^[0-9]{1,20}$`)
)

func operatorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", incident.ErrOperatorMessage, fmt.Sprintf(format, args...))
}

// secrets lists the values sanitize must cut from vendor text before it reaches an operator.
func (c smConfig) secrets() []string { return []string{c.Password, c.WebhookSecret} }

// parseConfig validates every field a vendor call relies on and returns operator messages, so a
// misconfigured channel is parked with a readable reason instead of being retried. Messages name
// the key, never its value.
func parseConfig(raw map[string]string) (smConfig, error) {
	base, err := baseURL(raw["instance_url"])
	if err != nil {
		return smConfig{}, err
	}
	cfg := smConfig{
		BaseURL:        base,
		TenantID:       strings.TrimSpace(raw["tenant_id"]),
		Username:       strings.TrimSpace(raw["username"]),
		Password:       raw["password"],
		ExternalSystem: strings.TrimSpace(raw["external_system"]),
		ServiceID:      strings.TrimSpace(raw["service_id"]),
		GroupID:        strings.TrimSpace(raw["default_assignment_group"]),
		CompletionCode: strings.TrimSpace(raw["completion_code"]),
		WebhookSecret:  raw["_webhook_secret"],
	}
	if !digits.MatchString(cfg.TenantID) {
		return smConfig{}, operatorf("tenant_id must be the numeric tenant ID")
	}
	for key, v := range map[string]string{"username": cfg.Username, "external_system": cfg.ExternalSystem, "completion_code": cfg.CompletionCode} {
		if v == "" || len(v) > 200 || hasControl(v) {
			return smConfig{}, operatorf("%s is required and must be a single line of at most 200 characters", key)
		}
	}
	if cfg.Password == "" || len(cfg.Password) > 500 || hasControl(cfg.Password) {
		return smConfig{}, operatorf("password is required and must be a single line")
	}
	if !digits.MatchString(cfg.ServiceID) {
		return smConfig{}, operatorf("service_id must be the numeric ID of the actual service")
	}
	if cfg.GroupID != "" && !digits.MatchString(cfg.GroupID) {
		return smConfig{}, operatorf("default_assignment_group must be a numeric group ID")
	}
	switch strings.ToLower(strings.TrimSpace(raw["resolve_phase"])) {
	case "", "review":
		cfg.ResolvePhase = "Review"
	case "close":
		cfg.ResolvePhase = "Close"
	default:
		return smConfig{}, operatorf("resolve_phase must be Review or Close")
	}
	if _, err = intField(raw, "poll_interval_minutes", 5, 0, 60); err != nil {
		return smConfig{}, err
	}
	if cfg.LookbackHours, err = intField(raw, "dedup_lookback_hours", 24, 1, 168); err != nil {
		return smConfig{}, err
	}
	if cfg.Severity, err = severityTable(raw["severity_map"]); err != nil {
		return smConfig{}, err
	}
	return cfg, nil
}

func hasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}

// baseURL accepts only an absolute https origin: the credentials travel in a body, so plain http
// is refused, and a path is refused because the REST prefix is appended by the plugin.
func baseURL(raw string) (string, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", operatorf("instance_url must be an absolute https:// URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.Path != "" {
		return "", operatorf("instance_url must be the bare tenant host, without credentials, a path such as /saw or /rest, a query or a fragment")
	}
	return s, nil
}

func intField(raw map[string]string, key string, def, lo, hi int) (int, error) {
	v := strings.TrimSpace(raw[key])
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, operatorf("%s must be a whole number from %d to %d", key, lo, hi)
	}
	return n, nil
}

func severityTable(raw string) (map[incident.Severity]sevFields, error) {
	out := make(map[incident.Severity]sevFields, len(defaultSeverity))
	for k, v := range defaultSeverity {
		out[k] = v
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out, nil
	}
	var override map[string]sevFields
	if err := json.Unmarshal([]byte(raw), &override); err != nil {
		return nil, operatorf("severity_map is not a JSON object of {ImpactScope, Urgency}")
	}
	for k, v := range override {
		sev := incident.Severity(k)
		if _, ok := defaultSeverity[sev]; !ok {
			return nil, operatorf("severity_map key %q is not critical, warning or info", sanitize(k))
		}
		if !validImpact[v.ImpactScope] || !validUrgency[v.Urgency] {
			return nil, operatorf("severity_map %q has an unknown ImpactScope or Urgency", k)
		}
		out[sev] = v
	}
	return out, nil
}
