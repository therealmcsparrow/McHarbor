// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// Test proves the credentials, the service desk and the request type form with read-only calls,
// so pressing Test connection never creates a request or alert.
func (c *Client) Test(ctx context.Context, raw map[string]string) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return configError(err)
	}
	return c.runTest(ctx, cfg)
}

func (c *Client) testRequest(ctx context.Context, cfg jsmConfig) error {
	if err := c.do(ctx, cfg, http.MethodGet, cfg.Site+"/rest/api/2/myself", nil, nil); err != nil {
		return err
	}
	desk := cfg.Site + "/rest/servicedeskapi/servicedesk/" + url.PathEscape(cfg.ServiceDeskID)
	if err := c.do(ctx, cfg, http.MethodGet, desk, nil, nil); err != nil {
		return err
	}
	var form struct {
		Fields []struct {
			FieldID string `json:"fieldId"`
		} `json:"requestTypeFields"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, desk+"/requesttype/"+url.PathEscape(cfg.RequestTypeID)+"/field", nil, &form); err != nil {
		return err
	}
	if cfg.SendPriority {
		found := false
		for _, f := range form.Fields {
			found = found || f.FieldID == "priority"
		}
		if !found {
			return fmt.Errorf("%w: priority is not on the request type form; disable Send priority or add it", incident.ErrOperatorMessage)
		}
	}
	if cfg.ReopenWindowMinutes > 0 {
		return fmt.Errorf("%w: reopen window is not supported in request mode and is treated as 0; set it to 0", incident.ErrOperatorMessage)
	}
	return nil
}

func (c *Client) testAlerts(ctx context.Context, cfg jsmConfig) error {
	if cfg.CloudID == "" {
		id, err := c.detectCloudID(ctx, cfg)
		if err != nil {
			return err
		}
		return fmt.Errorf("%w: Detected Cloud ID %s; paste it into Cloud ID and save", incident.ErrOperatorMessage, id)
	}
	return c.do(ctx, cfg, http.MethodGet, c.opsURL(cfg, "?size=1"), nil, nil)
}

// detectCloudID reads the site's Cloud ID from its public tenant_info endpoint, which alerts mode
// needs because the Operations API is addressed by it rather than by the site URL.
func (c *Client) detectCloudID(ctx context.Context, cfg jsmConfig) (string, error) {
	var tenant struct {
		CloudID string `json:"cloudId"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, cfg.Site+"/_edge/tenant_info", nil, &tenant); err != nil {
		return "", err
	}
	return sanitize(tenant.CloudID, cfg.secrets()...), nil
}
