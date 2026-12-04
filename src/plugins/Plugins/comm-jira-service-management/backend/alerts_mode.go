// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const aliasPrefix = "alias:"

func (c *Client) opsURL(cfg jsmConfig, path string) string {
	return c.opsBase + "/jsm/ops/api/" + url.PathEscape(cfg.CloudID) + "/v1/alerts" + path
}

// openAlert raises an Operations alert. JSM deduplicates an open alert with the same alias, and
// the create is asynchronous, so the ref falls back to the alias until the alert id exists.
func (c *Client) openAlert(ctx context.Context, cfg jsmConfig, ev incident.Event) (incident.Ref, error) {
	if cfg.CloudID == "" {
		return incident.Ref{}, fmt.Errorf("%w: cloud_id is empty; run Test connection once to detect it", incident.ErrOperatorMessage)
	}
	alias := hashKey(ev.DedupKey, 250)
	body := map[string]any{
		"message": truncate(ev.Title, 130), "alias": alias, "description": describe(ev),
		"priority": cfg.Severity[ev.Severity].Alert, "source": "McHarbor", "entity": ev.SubjectName,
		"tags":    []string{"mcharbor", ev.EnvironmentName},
		"details": map[string]string{"environment": ev.EnvironmentName, "alert": ev.AlertName, "link": ev.Link},
	}
	if cfg.TeamID != "" {
		body["responders"] = []map[string]string{{"id": cfg.TeamID, "type": "team"}}
	}
	var created struct {
		RequestID string `json:"requestId"`
	}
	if err := c.do(ctx, cfg, http.MethodPost, c.opsURL(cfg, ""), body, &created); err != nil {
		return incident.Ref{}, err
	}
	ref := incident.Ref{ExternalID: aliasPrefix + alias, Number: alias, URL: cfg.Site + "/jira/ops/alerts"}
	var st struct {
		Data struct {
			Success bool   `json:"success"`
			AlertID string `json:"alertId"`
		} `json:"data"`
	}
	if created.RequestID != "" && c.do(ctx, cfg, http.MethodGet, c.opsURL(cfg, "/requests/"+url.PathEscape(created.RequestID)), nil, &st) == nil && st.Data.AlertID != "" {
		ref.ExternalID = st.Data.AlertID
	}
	return ref, nil
}

// alertID resolves an alias ref to the alert id; an alias JSM has not processed yet is retryable.
func (c *Client) alertID(ctx context.Context, cfg jsmConfig, ref incident.Ref) (string, error) {
	if !strings.HasPrefix(ref.ExternalID, aliasPrefix) {
		return ref.ExternalID, nil
	}
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	q := url.Values{"alias": {strings.TrimPrefix(ref.ExternalID, aliasPrefix)}}
	if err := c.do(ctx, cfg, http.MethodGet, c.opsURL(cfg, "/alias?"+q.Encode()), nil, &out); err != nil {
		return "", err
	}
	if out.Data.ID == "" {
		return "", fmt.Errorf("comm-jira-service-management: alias not yet processed: %w", incident.ErrRetryable)
	}
	return out.Data.ID, nil
}

func (c *Client) noteAlert(ctx context.Context, cfg jsmConfig, ref incident.Ref, note string) error {
	id, err := c.alertID(ctx, cfg, ref)
	if err != nil {
		return err
	}
	if id == "" {
		return errors.New("comm-jira-service-management: refusing to note an empty alert id")
	}
	return c.do(ctx, cfg, http.MethodPost, c.opsURL(cfg, "/"+url.PathEscape(id)+"/notes"), map[string]string{"note": truncate(note, 25000)}, nil)
}

func (c *Client) closeAlert(ctx context.Context, cfg jsmConfig, ref incident.Ref) error {
	id, err := c.alertID(ctx, cfg, ref)
	if err != nil {
		return err
	}
	if id == "" {
		return errors.New("comm-jira-service-management: refusing to close an empty alert id")
	}
	return c.do(ctx, cfg, http.MethodPost, c.opsURL(cfg, "/"+url.PathEscape(id)+"/close"), map[string]string{"note": recoveryNote}, nil)
}
