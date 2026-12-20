// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// probeReport is what the two tenant-specific settings dedup and resolve depend on look like on
// this instance. A nil field means the metadata table answered 403 and the value is unknown.
type probeReport struct {
	Mode                string `json:"mode"`
	CorrelationIDLength *int   `json:"correlationIdLength"`
	CorrelationIDFits   *bool  `json:"correlationIdFits"`
	CloseCode           string `json:"closeCode,omitempty"`
	CloseCodeActive     *bool  `json:"closeCodeActive"`
}

// Test probes auth, table access and the two tenant-specific settings dedup and resolve depend
// on, with read-only calls: a test that opened a P1 on a production instance would page someone.
// A 403 on the metadata tables is ignored so the probe needs no admin role.
func (c *Client) Test(ctx context.Context, raw map[string]string) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	return c.testConfig(ctx, cfg)
}

// testConfig is Test on an already parsed config.
func (c *Client) testConfig(ctx context.Context, cfg snConfig) error {
	rep, err := c.probe(ctx, cfg)
	if err != nil {
		return err
	}
	if rep.CorrelationIDFits != nil && !*rep.CorrelationIDFits {
		return operatorf("incident correlation_id holds only %d characters on this instance; McHarbor needs %d", *rep.CorrelationIDLength, correlationMax)
	}
	if rep.CloseCodeActive != nil && !*rep.CloseCodeActive {
		return operatorf("close_code %q is not an active Resolution code choice on this instance", cfg.CloseCode)
	}
	return nil
}

// probe reads, without writing anything, what Test judges. It fails only on a call Test would
// fail on, so a report is always the full picture a passing or failing Test was based on.
func (c *Client) probe(ctx context.Context, cfg snConfig) (probeReport, error) {
	rep := probeReport{Mode: cfg.Mode}
	if cfg.Mode == modeEvent {
		return rep, c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/em_event?sysparm_limit=1&sysparm_fields=sys_id", nil, nil)
	}
	rep.CloseCode = cfg.CloseCode
	if err := c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/incident?sysparm_limit=1&sysparm_fields=sys_id,correlation_id", nil, nil); err != nil {
		return rep, err
	}
	var dict struct {
		Result []struct {
			MaxLength string `json:"max_length"`
		} `json:"result"`
	}
	q := url.Values{"sysparm_query": {"name=task^element=correlation_id"}, "sysparm_fields": {"max_length"}, "sysparm_limit": {"1"}}
	if err := c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/sys_dictionary?"+q.Encode(), nil, &dict); err != nil && !isStatus(err, http.StatusForbidden) {
		return rep, err
	}
	if len(dict.Result) == 1 {
		if n, convErr := strconv.Atoi(dict.Result[0].MaxLength); convErr == nil && n > 0 {
			fits := n >= correlationMax
			rep.CorrelationIDLength, rep.CorrelationIDFits = &n, &fits
			if !fits {
				return rep, nil
			}
		}
	}
	var choice struct {
		Result []struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	q = url.Values{"sysparm_query": {"name=incident^element=close_code^inactive=false^value=" + cfg.CloseCode}, "sysparm_fields": {"value"}, "sysparm_limit": {"1"}}
	if err := c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/sys_choice?"+q.Encode(), nil, &choice); err != nil {
		if isStatus(err, http.StatusForbidden) {
			return rep, nil
		}
		return rep, err
	}
	active := len(choice.Result) > 0
	rep.CloseCodeActive = &active
	return rep, nil
}
