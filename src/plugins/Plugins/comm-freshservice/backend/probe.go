// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
)

// probeToken is a well-formed token no real ticket carries, so the probe query is valid for the
// account without ever matching one.
const probeToken = "mchkprobe0000000000"

// builtinFields are ticket fields Open always sets, so a "required for closure" mark on them
// never needs resolve_fields.
var builtinFields = map[string]bool{
	"subject": true, "description": true, "requester": true, "email": true, "status": true,
	"priority": true, "urgency": true, "impact": true, "source": true, "type": true, "group": true,
}

type formField struct {
	Name               string `json:"name"`
	RequiredForClosure bool   `json:"required_for_closure"`
}

// Test proves the key, the dedup filter and the closure fields with read-only calls, so pressing
// Test connection never creates a ticket. The requester is not probed: Freshservice creates an
// unknown requester on ticket create, so a lookup could only ever warn.
func (c *Client) Test(ctx context.Context, raw map[string]string) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	var me struct{}
	if err := c.do(ctx, cfg, http.MethodGet, "/api/v2/agents/me", nil, &me); err != nil {
		return err
	}
	var hits struct{}
	if err := c.do(ctx, cfg, http.MethodGet, filterPath(strings.Replace(liveQuery(cfg, probeToken), "(status:2 OR status:3)", "status:2", 1)), nil, &hits); err != nil {
		if isStatus(err, http.StatusBadRequest) {
			return operatorf("the dedup filter is not available on this account; switch Correlation to custom_field and create the field")
		}
		return err
	}
	var fields struct {
		TicketFields []formField `json:"ticket_fields"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, "/api/v2/ticket_form_fields", nil, &fields); err != nil {
		return err
	}
	if cfg.CorrelationMode == "custom_field" && !hasField(fields.TicketFields, cfg.CorrelationField) {
		return operatorf("the custom ticket field %s does not exist; create a single-line text field with that name", sanitize(cfg.CorrelationField))
	}
	var missing []string
	for _, f := range fields.TicketFields {
		if f.RequiredForClosure && !builtinFields[f.Name] && !coveredByResolve(cfg, f.Name) {
			missing = append(missing, f.Name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return operatorf("fields required when resolving are not in resolve_fields: %s", sanitize(strings.Join(missing, ", ")))
	}
	return nil
}

func hasField(fields []formField, name string) bool {
	for _, f := range fields {
		if fieldMatches(f.Name, name) {
			return true
		}
	}
	return false
}

// fieldMatches accepts the exact name or the account-suffixed form Freshservice gives custom
// fields (resolution_code_123456).
func fieldMatches(actual, want string) bool {
	return actual == want || strings.HasPrefix(actual, want+"_")
}

func coveredByResolve(cfg fsConfig, name string) bool {
	if cfg.Category != "" && name == "category" {
		return true
	}
	for k := range cfg.ResolveFields {
		if fieldMatches(name, k) {
			return true
		}
	}
	if cf, ok := cfg.ResolveFields["custom_fields"].(map[string]any); ok {
		for k := range cf {
			if fieldMatches(name, k) {
				return true
			}
		}
	}
	return false
}

func isStatus(err error, code int) bool {
	var se *statusError
	return errors.As(err, &se) && se.Code == code
}
