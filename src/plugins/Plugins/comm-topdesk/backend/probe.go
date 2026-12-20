// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Test proves read access and that every configured name exists, with read-only calls: a create
// cannot be probed without making an incident, and a wrong name otherwise only surfaces as a 400
// on the first real alert.
func (c *Client) Test(ctx context.Context, raw map[string]string) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	return c.testConfig(ctx, cfg)
}

// testConfig is Test on an already parsed config.
func (c *Client) testConfig(ctx context.Context, cfg tdConfig) error {
	if _, err := c.do(ctx, cfg, http.MethodGet, "/incidents?pageSize=1&fields=id", nil, nil); err != nil {
		return err
	}
	if cfg.OperatorGroup != "" {
		if _, err := c.do(ctx, cfg, http.MethodGet, "/incidents/operatorgroups/lookup/"+url.PathEscape(cfg.OperatorGroup), nil, nil); err != nil {
			if !isStatus(err, http.StatusNotFound) {
				return err
			}
			return operatorf("the operator group ID was not found or is not visible to the API account")
		}
	}
	checks := []struct {
		list, label string
		names       []string
	}{
		{"/incidents/closure_codes", "closure code", []string{cfg.ClosureCode}},
		{"/incidents/statuses", "processing status", []string{cfg.ResolvedStatus, cfg.ReopenStatus, cfg.AckStatus}},
		{"/incidents/entry_types", "entry type", []string{cfg.EntryType}},
		{"/incidents/call_types", "call type", []string{cfg.CallType}},
		{"/incidents/categories", "category", []string{cfg.Category}},
		{"/incidents/subcategories", "subcategory", []string{cfg.Subcategory}},
		{"/incidents/impacts", "impact", cfg.levelNames(func(l levelNames) string { return l.Impact })},
		{"/incidents/urgencies", "urgency", cfg.levelNames(func(l levelNames) string { return l.Urgency })},
		{"/incidents/priorities", "priority", cfg.levelNames(func(l levelNames) string { return l.Priority })},
	}
	for _, ch := range checks {
		if err := c.checkNames(ctx, cfg, ch.list, ch.label, ch.names); err != nil {
			return err
		}
	}
	return nil
}

// checkNames fails naming the field and the offending value, never the tenant's own list.
func (c *Client) checkNames(ctx context.Context, cfg tdConfig, list, label string, names []string) error {
	want := make([]string, 0, len(names))
	for _, n := range names {
		if n != "" {
			want = append(want, n)
		}
	}
	if len(want) == 0 {
		return nil
	}
	var have []tdName
	if _, err := c.do(ctx, cfg, http.MethodGet, list, nil, &have); err != nil {
		return fmt.Errorf("list %s: %w", label, err)
	}
	for _, n := range want {
		if !slices.ContainsFunc(have, func(h tdName) bool { return strings.EqualFold(h.Name, n) }) {
			return operatorf("the configured %s %q does not exist in TOPdesk", label, sanitize(n))
		}
	}
	return nil
}

func (cfg tdConfig) levelNames(pick func(levelNames) string) []string {
	out := make([]string, 0, len(cfg.Levels))
	for _, l := range cfg.Levels {
		out = append(out, pick(l))
	}
	return out
}
