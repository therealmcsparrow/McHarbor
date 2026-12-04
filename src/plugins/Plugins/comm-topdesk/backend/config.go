// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const maxNameRunes = 100

// levelNames is the impact, urgency and priority names one McHarbor severity maps to; an empty
// name is not sent, so TOPdesk applies its own default for that field.
type levelNames struct {
	Impact   string `json:"impact"`
	Urgency  string `json:"urgency"`
	Priority string `json:"priority"`
}

// tdConfig is the validated channel configuration. The host passes a raw map on every call and an
// operator may have edited the channel in between, so each call parses it afresh.
type tdConfig struct {
	BaseURL, Login, Token                      string
	CallerEmail, CallerName, OperatorGroup     string
	EntryType, CallType, Category, Subcategory string
	ClosureCode, ResolvedStatus, ReopenStatus  string
	AckStatus, WebhookSecret                   string
	Invisible, UpdateOnRepeat                  bool
	ReopenMinutes, PollMinutes                 int
	Levels                                     map[incident.Severity]levelNames
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func operatorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", incident.ErrOperatorMessage, fmt.Sprintf(format, args...))
}

// parseConfig validates every field a vendor call relies on and returns operator messages, so a
// misconfigured channel is parked with a readable reason instead of being retried.
func parseConfig(raw map[string]string) (tdConfig, error) {
	base, err := baseURL(raw["instance_url"])
	if err != nil {
		return tdConfig{}, err
	}
	g := func(k string) string { return strings.TrimSpace(raw[k]) }
	cfg := tdConfig{
		BaseURL: base, Login: g("login_name"), Token: g("application_token"),
		CallerEmail: g("caller_email"), CallerName: g("caller_name"), OperatorGroup: g("default_assignment_group"),
		EntryType: g("entry_type"), CallType: g("call_type"), Category: g("category"), Subcategory: g("subcategory"),
		ClosureCode: g("closure_code"), ResolvedStatus: g("resolved_status"), ReopenStatus: g("reopen_status"),
		AckStatus: g("ack_status"), WebhookSecret: raw["_webhook_secret"],
	}
	if cfg.Login == "" || cfg.Token == "" {
		return tdConfig{}, operatorf("login_name and application_token are required")
	}
	if strings.ContainsAny(cfg.Login, "\r\n:") || strings.ContainsAny(cfg.Token, "\r\n") {
		return tdConfig{}, operatorf("login_name and application_token must be single-line values, and the login name must not contain a colon")
	}
	if cfg.CallerEmail != "" {
		if addr, err := mail.ParseAddress(cfg.CallerEmail); err != nil || addr.Address != cfg.CallerEmail {
			return tdConfig{}, operatorf("caller_email must be a plain e-mail address")
		}
	}
	if cfg.CallerName == "" {
		cfg.CallerName = "McHarbor"
	}
	if cfg.OperatorGroup != "" && !uuidPattern.MatchString(cfg.OperatorGroup) {
		return tdConfig{}, operatorf("default_assignment_group must be the UUID of an operator group")
	}
	for key, v := range map[string]string{
		"caller_name": cfg.CallerName, "entry_type": cfg.EntryType, "call_type": cfg.CallType, "category": cfg.Category,
		"subcategory": cfg.Subcategory, "closure_code": cfg.ClosureCode, "resolved_status": cfg.ResolvedStatus,
		"reopen_status": cfg.ReopenStatus, "ack_status": cfg.AckStatus,
	} {
		if err := checkName(key, v); err != nil {
			return tdConfig{}, err
		}
	}
	if cfg.Invisible, err = boolField(raw, "action_invisible_for_caller"); err != nil {
		return tdConfig{}, err
	}
	if cfg.UpdateOnRepeat, err = boolField(raw, "update_on_repeat"); err != nil {
		return tdConfig{}, err
	}
	if cfg.ReopenMinutes, err = intField(raw, "reopen_window_minutes", 0, 0, 1440); err != nil {
		return tdConfig{}, err
	}
	if cfg.PollMinutes, err = intField(raw, "poll_interval_minutes", 5, 0, 60); err != nil {
		return tdConfig{}, err
	}
	if cfg.Levels, err = severityLevels(raw["severity_map"]); err != nil {
		return tdConfig{}, err
	}
	return cfg, nil
}

// api returns the absolute Incident Management API URL for path, which may carry a query.
func (c tdConfig) api(path string) string { return c.BaseURL + "/tas/api" + path }

// baseURL accepts only an absolute https URL without credentials, query or fragment, because the
// application token travels in a header. A trailing /tas is dropped: admins paste what the
// browser shows, and the plugin adds the API path itself.
func baseURL(raw string) (string, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	s = strings.TrimSuffix(s, "/tas")
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", operatorf("the TOPdesk URL must be an absolute https:// URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", operatorf("the TOPdesk URL must not carry credentials, a query or a fragment")
	}
	return s, nil
}

// checkName bounds a searchlist name: TOPdesk names are short, and a control character in one
// would only ever be a paste error.
func checkName(key, v string) error {
	if utf8.RuneCountInString(v) > maxNameRunes {
		return operatorf("%s must be at most %d characters", key, maxNameRunes)
	}
	if strings.IndexFunc(v, unicode.IsControl) >= 0 {
		return operatorf("%s must not contain control characters", key)
	}
	return nil
}

func boolField(raw map[string]string, key string) (bool, error) {
	v := strings.TrimSpace(raw[key])
	if v == "" {
		return true, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, operatorf("%s must be true or false", key)
	}
	return b, nil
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

// severityLevels parses the severity map strictly: an unknown severity or field is almost always
// a typo that would otherwise silently send nothing.
func severityLevels(raw string) (map[incident.Severity]levelNames, error) {
	raw = strings.TrimSpace(raw)
	out := map[incident.Severity]levelNames{}
	if raw == "" {
		return out, nil
	}
	var in map[string]levelNames
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in == nil {
		return nil, operatorf("severity_map must be a JSON object of impact, urgency and priority names per severity")
	}
	for k, v := range in {
		sev := incident.Severity(k)
		if sev != incident.SeverityCritical && sev != incident.SeverityWarning && sev != incident.SeverityInfo {
			return nil, operatorf("severity_map key %q is not critical, warning or info", sanitize(k))
		}
		for field, name := range map[string]string{"impact": v.Impact, "urgency": v.Urgency, "priority": v.Priority} {
			if err := checkName("severity_map "+k+" "+field, name); err != nil {
				return nil, err
			}
		}
		out[sev] = v
	}
	return out, nil
}
