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

const (
	modeIncident = "incident"
	modeEvent    = "event"
	authBasic    = "basic"
	authOAuth    = "oauth"
)

// sevFields is what one McHarbor severity maps to: impact and urgency for an incident (priority
// is computed by ServiceNow from them) or severity for an Event Management event.
type sevFields struct {
	Impact   string `json:"impact"`
	Urgency  string `json:"urgency"`
	Severity string `json:"severity"`
}

// snConfig is the validated channel configuration; every lifecycle call parses it afresh because
// the host passes the raw map and an operator may have edited the channel in between.
type snConfig struct {
	BaseURL         string
	Mode            string
	AuthType        string
	Username        string
	Password        string
	ClientID        string
	ClientSecret    string
	CallerID        string
	AssignmentGroup string
	Category        string
	CloseCode       string
	EventSource     string
	ReopenMinutes   int
	VerifySignature bool
	WebhookSecret   string
	Severity        map[incident.Severity]sevFields
}

var defaultSeverity = map[incident.Severity]sevFields{
	incident.SeverityCritical: {Impact: "1", Urgency: "1", Severity: "1"},
	incident.SeverityWarning:  {Impact: "2", Urgency: "2", Severity: "4"},
	incident.SeverityInfo:     {Impact: "3", Urgency: "3", Severity: "5"},
}

var (
	impactUrgency = regexp.MustCompile(`^[1-3]$`)
	eventSeverity = regexp.MustCompile(`^[1-5]$`)
)

func operatorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", incident.ErrOperatorMessage, fmt.Sprintf(format, args...))
}

// parseConfig validates every field a vendor call relies on and returns operator messages, so a
// misconfigured channel is parked with a readable reason instead of being retried.
func parseConfig(raw map[string]string) (snConfig, error) {
	base, err := baseURL(raw["instance_url"])
	if err != nil {
		return snConfig{}, err
	}
	cfg := snConfig{
		BaseURL:         base,
		Mode:            strings.TrimSpace(raw["mode"]),
		AuthType:        strings.TrimSpace(raw["auth_type"]),
		Username:        strings.TrimSpace(raw["username"]),
		Password:        raw["password"],
		ClientID:        strings.TrimSpace(raw["client_id"]),
		ClientSecret:    raw["client_secret"],
		CallerID:        strings.TrimSpace(raw["caller_id"]),
		AssignmentGroup: strings.TrimSpace(raw["default_assignment_group"]),
		Category:        strings.TrimSpace(raw["category"]),
		CloseCode:       strings.TrimSpace(raw["close_code"]),
		EventSource:     strings.TrimSpace(raw["event_source"]),
		WebhookSecret:   raw["_webhook_secret"],
		VerifySignature: strings.TrimSpace(raw["verify_signature"]) != "false",
	}
	if cfg.Mode == "" {
		cfg.Mode = modeIncident
	}
	if cfg.Mode != modeIncident && cfg.Mode != modeEvent {
		return snConfig{}, operatorf("mode must be incident or event")
	}
	if cfg.AuthType == "" {
		cfg.AuthType = authBasic
	}
	switch cfg.AuthType {
	case authBasic:
		if cfg.Username == "" || cfg.Password == "" {
			return snConfig{}, operatorf("username and password are required for basic authentication")
		}
	case authOAuth:
		if cfg.ClientID == "" || cfg.ClientSecret == "" {
			return snConfig{}, operatorf("client_id and client_secret are required for OAuth authentication")
		}
	default:
		return snConfig{}, operatorf("auth_type must be basic or oauth")
	}
	if cfg.CloseCode == "" {
		cfg.CloseCode = "Solution provided"
	}
	// close_code is written into an encoded query by Test, where ^ is the operator. An instance evaluates a javascript: or gs. value
	// there, so those are refused too.
	lowerClose := strings.ToLower(cfg.CloseCode)
	if strings.Contains(cfg.CloseCode, "^") || strings.Contains(lowerClose, "javascript") || strings.HasPrefix(lowerClose, "gs.") || strings.IndexFunc(cfg.CloseCode, unicode.IsControl) >= 0 {
		return snConfig{}, operatorf("close_code must not contain ^, javascript: or control characters")
	}
	if cfg.EventSource == "" {
		cfg.EventSource = "McHarbor"
	}
	if cfg.ReopenMinutes, err = intField(raw, "reopen_window_minutes", 0, 1440); err != nil {
		return snConfig{}, err
	}
	if _, err = intField(raw, "poll_interval_minutes", 0, 60); err != nil {
		return snConfig{}, err
	}
	if cfg.Severity, err = severityTable(raw["severity_map"]); err != nil {
		return snConfig{}, err
	}
	return cfg, nil
}

// baseURL accepts only an absolute https URL with no path, credentials, query or fragment,
// because the credentials travel in a header and every API path is appended to it.
func baseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", operatorf("instance_url must be an absolute https:// URL such as https://acme.service-now.com")
	}
	if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", operatorf("instance_url must be only the https host, with no path, credentials, query or fragment")
	}
	return "https://" + u.Host, nil
}

func intField(raw map[string]string, key string, lo, hi int) (int, error) {
	v := strings.TrimSpace(raw[key])
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, operatorf("%s must be a whole number from %d to %d", key, lo, hi)
	}
	return n, nil
}

// severityTable merges the optional JSON override over the defaults and validates each value,
// because impact and urgency are choice codes and an invalid one is silently dropped by the instance.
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
		return nil, operatorf("severity_map is not a JSON object of strings, for example {\"critical\":{\"impact\":\"1\",\"urgency\":\"2\"}}")
	}
	for k, v := range override {
		sev := incident.Severity(k)
		merged, ok := out[sev]
		if !ok {
			return nil, operatorf("severity_map key %q is not critical, warning or info", sanitize(k))
		}
		if v.Impact != "" {
			merged.Impact = v.Impact
		}
		if v.Urgency != "" {
			merged.Urgency = v.Urgency
		}
		if v.Severity != "" {
			merged.Severity = v.Severity
		}
		if !impactUrgency.MatchString(merged.Impact) || !impactUrgency.MatchString(merged.Urgency) || !eventSeverity.MatchString(merged.Severity) {
			return nil, operatorf("severity_map %q needs impact and urgency 1-3 and severity 1-5", k)
		}
		out[sev] = merged
	}
	return out, nil
}
