// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// sevFields is one row of the severity map: the request priority name and the alert priority.
type sevFields struct {
	Priority string `json:"priority"`
	Alert    string `json:"alert"`
}

// jsmConfig is a parsed and validated channel config; Site never has a trailing slash.
type jsmConfig struct {
	Site, Deployment, Mode, Email, Token               string
	ServiceDeskID, RequestTypeID, ProjectKey, OnBehalf string
	ResolveTransition, ResolutionName, CloudID, TeamID string
	CancelResolutions                                  map[string]bool
	SendPriority, VerifySignature, UpdateOnRepeat      bool
	ReopenWindowMinutes                                int
	WebhookSecret                                      string
	Severity                                           map[incident.Severity]sevFields
}

var defaultSeverity = map[incident.Severity]sevFields{
	incident.SeverityCritical: {Priority: "Highest", Alert: "P1"},
	incident.SeverityWarning:  {Priority: "Medium", Alert: "P3"},
	incident.SeverityInfo:     {Priority: "Low", Alert: "P5"},
}

// secrets lists the values that must never reach an error text.
func (c jsmConfig) secrets() []string { return []string{c.Token, c.WebhookSecret} }

// parseConfig validates the channel config. It refuses everything that would send the API token
// to a place the operator did not mean: plain http, credentials or a query in the URL.
func parseConfig(raw map[string]string) (jsmConfig, error) {
	get := func(k, d string) string {
		if v := strings.TrimSpace(raw[k]); v != "" {
			return v
		}
		return d
	}
	c := jsmConfig{
		Deployment: get("deployment", "cloud"), Mode: get("mode", "request"), Email: get("email", ""),
		Token: raw["api_token"], ServiceDeskID: get("service_desk_id", ""), RequestTypeID: get("request_type_id", ""),
		ProjectKey: get("project_key", ""), OnBehalf: get("raise_on_behalf_of", ""),
		ResolveTransition: get("resolve_transition", "Resolve"), ResolutionName: strings.TrimSpace(raw["resolution_name"]),
		CloudID: get("cloud_id", ""), TeamID: get("default_assignment_group", ""),
		SendPriority: raw["send_priority"] != "false", VerifySignature: raw["verify_signature"] != "false",
		UpdateOnRepeat: raw["update_on_repeat"] != "false",
		WebhookSecret:  raw["_webhook_secret"], CancelResolutions: map[string]bool{},
	}
	if _, set := raw["resolution_name"]; !set {
		c.ResolutionName = "Done"
	}
	if v := strings.TrimSpace(raw["reopen_window_minutes"]); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1440 {
			return jsmConfig{}, errors.New("comm-jira-service-management: reopen_window_minutes must be 0 to 1440")
		}
		c.ReopenWindowMinutes = n
	}
	for _, r := range strings.Split(get("cancel_resolutions", "Won't Do,Declined,Cancelled,Duplicate"), ",") {
		if r = strings.TrimSpace(r); r != "" {
			c.CancelResolutions[strings.ToLower(r)] = true
		}
	}
	u, err := url.Parse(strings.TrimSpace(raw["instance_url"]))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return jsmConfig{}, errors.New("comm-jira-service-management: instance_url must be an https URL")
	}
	c.Site = "https://" + u.Host + strings.TrimRight(u.Path, "/")
	if c.Deployment != "cloud" && c.Deployment != "datacenter" {
		return jsmConfig{}, fmt.Errorf("comm-jira-service-management: deployment %q is not cloud or datacenter", c.Deployment)
	}
	if c.Mode != "request" && c.Mode != "alerts" {
		return jsmConfig{}, fmt.Errorf("comm-jira-service-management: mode %q is not request or alerts", c.Mode)
	}
	if c.Mode == "alerts" && c.Deployment != "cloud" {
		return jsmConfig{}, errors.New("comm-jira-service-management: alerts mode needs JSM Cloud")
	}
	if c.Token == "" || (c.Deployment == "cloud" && c.Email == "") {
		return jsmConfig{}, errors.New("comm-jira-service-management: Cloud needs email and api_token; Data Center needs a PAT in api_token")
	}
	if c.Mode == "request" && (c.ServiceDeskID == "" || c.RequestTypeID == "" || c.ProjectKey == "") {
		return jsmConfig{}, errors.New("comm-jira-service-management: service_desk_id, request_type_id and project_key are required in request mode")
	}
	c.Severity = map[incident.Severity]sevFields{}
	for k, v := range defaultSeverity {
		c.Severity[k] = v
	}
	if s := strings.TrimSpace(raw["severity_map"]); s != "" {
		var over map[incident.Severity]sevFields
		if err := json.Unmarshal([]byte(s), &over); err != nil {
			return jsmConfig{}, fmt.Errorf("comm-jira-service-management: severity_map is not valid JSON: %w", err)
		}
		for k, v := range over {
			b := c.Severity[k]
			if v.Priority != "" {
				b.Priority = v.Priority
			}
			if v.Alert != "" {
				b.Alert = v.Alert
			}
			c.Severity[k] = b
		}
	}
	return c, nil
}
