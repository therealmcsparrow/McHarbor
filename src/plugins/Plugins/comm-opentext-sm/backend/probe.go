// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Test proves login and the Authorized User binding with a read that returns no incidents, so a
// connectivity check never copies incident data into McHarbor. It drops the cached token first so
// the password in the form, not an earlier session, is what is proven.
func (c *Client) Test(ctx context.Context, raw map[string]string) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	c.forget(cfg)
	q := url.Values{}
	q.Set("type", "Incident")
	q.Set("system", cfg.ExternalSystem)
	q.Set("time", strconv.FormatInt(c.now().UnixMilli(), 10))
	q.Set("skip", "0")
	q.Set("size", "1")
	q.Set("layout", "Id")
	var resp cesGetResponse
	if err := c.call(ctx, cfg, http.MethodGet, "?"+q.Encode(), nil, &resp); err != nil {
		return err
	}
	if resp.Meta.CompletionStatus != "" && resp.Meta.CompletionStatus != "OK" {
		return operatorf("OpenText Service Management did not accept external system %q", sanitize(cfg.ExternalSystem))
	}
	return nil
}
