// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

var (
	_ plugin.NotificationAdapterClient = (*Client)(nil)
	_ incident.LifecycleClient         = (*Client)(nil)
	_ incident.WebhookParser           = (*Client)(nil)
	_ incident.Poller                  = (*Client)(nil)
)

// configError turns a config failure into a message the operator may see; parseConfig never
// puts a credential into its errors.
func configError(err error) error {
	return fmt.Errorf("%w: %s", incident.ErrOperatorMessage, err.Error())
}

// Open returns the live request for ev.DedupKey (found by label or summary token) or creates one; in alerts mode JSM's alias dedup makes a retried create harmless.
func (c *Client) Open(ctx context.Context, raw map[string]string, ev incident.Event) (incident.Ref, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return incident.Ref{}, configError(err)
	}
	if cfg.Mode == "alerts" {
		return c.openAlert(ctx, cfg, ev)
	}
	return c.openRequest(ctx, cfg, ev)
}

// Update adds an internal comment (request mode) or an alert note; it never changes status.
func (c *Client) Update(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return configError(err)
	}
	if !cfg.UpdateOnRepeat {
		return nil
	}
	text := "Fired again in McHarbor.\n" + describe(ev)
	if cfg.Mode == "alerts" {
		return c.noteAlert(ctx, cfg, ref, text)
	}
	return c.commentRequest(ctx, cfg, ref.Number, text)
}

// Resolve applies the configured transition (request mode) or closes the alert, looking the alert up by alias when the async create had not produced an ID yet.
func (c *Client) Resolve(ctx context.Context, raw map[string]string, ref incident.Ref, _ incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return configError(err)
	}
	if cfg.Mode == "alerts" {
		return c.closeAlert(ctx, cfg, ref)
	}
	return c.resolveRequest(ctx, cfg, ref.Number)
}

// Send opens a request or alert for callers outside the incident lifecycle, under a random key so
// each notification stands alone.
func (c *Client) Send(ctx context.Context, raw map[string]string, msg plugin.NotificationMessage) error {
	var rnd [12]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return fmt.Errorf("comm-jira-service-management: random key: %w", err)
	}
	sev := incident.SeverityInfo
	switch strings.ToLower(msg.Level) {
	case "error", "critical":
		sev = incident.SeverityCritical
	case "warning":
		sev = incident.SeverityWarning
	}
	title := strings.Join(strings.Fields(msg.Title), " ")
	if title == "" {
		title = "McHarbor notification"
	}
	message := msg.Message
	if strings.TrimSpace(message) == "" {
		message = title
	}
	_, err := c.Open(ctx, raw, incident.Event{DedupKey: "send-" + hex.EncodeToString(rnd[:]), State: incident.StateFiring, Severity: sev, Title: title, Message: message})
	return err
}
