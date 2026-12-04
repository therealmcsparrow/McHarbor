// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// sevFields is the Freshservice priority triple one McHarbor severity maps to.
type sevFields struct {
	Priority int `json:"priority"`
	Urgency  int `json:"urgency"`
	Impact   int `json:"impact"`
}

// fsConfig is the validated channel configuration; every lifecycle call parses it afresh because
// the host passes the raw map and an operator may have edited the channel in between.
type fsConfig struct {
	BaseURL          string
	APIKey           string
	RequesterEmail   string
	Category         string
	CorrelationMode  string
	CorrelationField string
	WebhookSecret    string
	GroupID          int
	SourceID         int
	ReopenMinutes    int
	ResolveFields    map[string]any
	AckStatus        map[int]bool
	CancelStatus     map[int]bool
	Severity         map[incident.Severity]sevFields
}

var correlationFieldName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

var defaultSeverity = map[incident.Severity]sevFields{
	incident.SeverityCritical: {Priority: 4, Urgency: 3, Impact: 3},
	incident.SeverityWarning:  {Priority: 3, Urgency: 2, Impact: 2},
	incident.SeverityInfo:     {Priority: 1, Urgency: 1, Impact: 1},
}

func operatorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", incident.ErrOperatorMessage, fmt.Sprintf(format, args...))
}

// parseConfig validates every field a vendor call relies on and returns operator messages, so a
// misconfigured channel is parked with a readable reason instead of being retried.
func parseConfig(raw map[string]string) (fsConfig, error) {
	base, err := baseURL(raw["instance_url"])
	if err != nil {
		return fsConfig{}, err
	}
	cfg := fsConfig{
		BaseURL:          base,
		APIKey:           strings.TrimSpace(raw["api_key"]),
		RequesterEmail:   strings.TrimSpace(raw["requester_email"]),
		Category:         strings.TrimSpace(raw["category"]),
		CorrelationMode:  strings.TrimSpace(raw["correlation_mode"]),
		CorrelationField: strings.TrimSpace(raw["correlation_field"]),
		WebhookSecret:    raw["_webhook_secret"],
	}
	if cfg.APIKey == "" {
		return fsConfig{}, operatorf("api_key is required")
	}
	if strings.ContainsAny(cfg.APIKey, "\r\n") {
		return fsConfig{}, operatorf("api_key must be a single line")
	}
	if addr, err := mail.ParseAddress(cfg.RequesterEmail); err != nil || addr.Address != cfg.RequesterEmail {
		return fsConfig{}, operatorf("requester_email must be a plain email address")
	}
	switch cfg.CorrelationMode {
	case "":
		cfg.CorrelationMode = "tag"
	case "tag":
	case "custom_field":
		if !correlationFieldName.MatchString(cfg.CorrelationField) {
			return fsConfig{}, operatorf("correlation_field must be a lowercase field name (letters, digits and underscores) when correlation_mode is custom_field")
		}
	default:
		return fsConfig{}, operatorf("correlation_mode must be tag or custom_field")
	}
	if cfg.GroupID, err = intField(raw, "default_assignment_group", 0, 0, 1<<53); err != nil {
		return fsConfig{}, err
	}
	if cfg.SourceID, err = intField(raw, "source_id", 2, 1, 1<<31); err != nil {
		return fsConfig{}, err
	}
	if cfg.ReopenMinutes, err = intField(raw, "reopen_window_minutes", 0, 0, 1440); err != nil {
		return fsConfig{}, err
	}
	if _, err = intField(raw, "poll_interval_minutes", 5, 0, 60); err != nil {
		return fsConfig{}, err
	}
	if cfg.ResolveFields, err = resolveFields(raw["resolve_fields"]); err != nil {
		return fsConfig{}, err
	}
	if cfg.AckStatus, err = idSet(raw, "ack_status_ids"); err != nil {
		return fsConfig{}, err
	}
	if cfg.CancelStatus, err = idSet(raw, "cancel_status_ids"); err != nil {
		return fsConfig{}, err
	}
	if cfg.Severity, err = severityTable(raw["severity_map"]); err != nil {
		return fsConfig{}, err
	}
	return cfg, nil
}

// baseURL accepts only an absolute https URL without credentials, query or fragment, because the
// API key travels in a header.
func baseURL(raw string) (string, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", operatorf("the helpdesk URL must be an absolute https:// URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", operatorf("the helpdesk URL must not carry credentials, a query or a fragment")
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

func idSet(raw map[string]string, key string) (map[int]bool, error) {
	out := map[int]bool{}
	for _, part := range strings.Split(raw[key], ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n <= 0 {
			return nil, operatorf("%s must be a comma-separated list of status ids", key)
		}
		out[n] = true
	}
	return out, nil
}

// resolveFields parses the JSON merged into the resolve PUT; status, tags and id are refused
// because status is the plugin's own, tags would replace the correlation tag and id is the key.
func resolveFields(raw string) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return nil, operatorf("resolve_fields is not a JSON object")
	}
	for _, banned := range []string{"status", "tags", "id"} {
		if _, ok := out[banned]; ok {
			return nil, operatorf("resolve_fields must not contain %q", banned)
		}
	}
	return out, nil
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
		return nil, operatorf("severity_map is not a JSON object of {priority, urgency, impact}")
	}
	for k, v := range override {
		sev := incident.Severity(k)
		if _, ok := defaultSeverity[sev]; !ok {
			return nil, operatorf("severity_map key %q is not critical, warning or info", k)
		}
		if v.Priority < 1 || v.Priority > 4 || v.Urgency < 1 || v.Urgency > 3 || v.Impact < 1 || v.Impact > 3 {
			return nil, operatorf("severity_map %q needs priority 1-4, urgency 1-3 and impact 1-3", k)
		}
		out[sev] = v
	}
	return out, nil
}
