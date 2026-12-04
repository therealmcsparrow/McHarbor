// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	correlationDisplay = "McHarbor"
	incidentFields     = "sys_id,number,state,correlation_id,assigned_to.user_name,sys_updated_on,close_notes"
)

// Client is stateless apart from its transport and clock, which tests replace.
type Client struct {
	hc  *http.Client
	now func() time.Time
}

// NewClient returns a Client on hc, or on a guarded transport that refuses redirects when hc is
// nil, because following one would carry the credentials to whatever host the instance names.
func NewClient(hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{
			Timeout:       callTimeout + 5*time.Second,
			Transport:     guardedTransport(),
			CheckRedirect: refuseRedirect,
		}
	}
	return &Client{hc: hc, now: time.Now}
}

var (
	_ plugin.NotificationAdapterClient = (*Client)(nil)
	_ incident.LifecycleClient         = (*Client)(nil)
	_ incident.WebhookParser           = (*Client)(nil)
	_ incident.Poller                  = (*Client)(nil)
)

type snIncident struct {
	SysID         string `json:"sys_id"`
	Number        string `json:"number"`
	State         string `json:"state"`
	CorrelationID string `json:"correlation_id"`
	AssignedTo    string `json:"assigned_to.user_name"`
	UpdatedOn     string `json:"sys_updated_on"`
	CloseNotes    string `json:"close_notes"`
}

// Open returns the active incident for ev.DedupKey or creates one; a retried Open after a lost
// response finds the first incident through correlation_id instead of inserting a second.
func (c *Client) Open(ctx context.Context, raw map[string]string, ev incident.Event) (incident.Ref, error) {
	if err := ev.Validate(); err != nil {
		return incident.Ref{}, err
	}
	cfg, err := parseConfig(raw)
	if err != nil {
		return incident.Ref{}, err
	}
	if cfg.Mode == modeEvent {
		return c.sendEvent(ctx, cfg, ev, cfg.Severity[ev.Severity].Severity)
	}
	ck := correlationKey(ev.DedupKey, correlationMax)
	found, ok, err := c.findIncident(ctx, cfg, ck)
	if err != nil {
		return incident.Ref{}, err
	}
	if ok {
		if found.State == "6" {
			if err := c.patch(ctx, cfg, found.SysID, map[string]string{"state": "2", "work_notes": "Re-fired in McHarbor: " + ev.Message}); err != nil {
				return incident.Ref{}, err
			}
		}
		return c.ref(cfg, found), nil
	}
	sev := cfg.Severity[ev.Severity]
	body := map[string]string{
		"short_description":   truncate(ev.Title, maxSummary),
		"description":         describe(ev),
		"impact":              sev.Impact,
		"urgency":             sev.Urgency,
		"correlation_id":      ck,
		"correlation_display": correlationDisplay,
		"contact_type":        "monitoring",
	}
	setIf(body, "caller_id", cfg.CallerID)
	setIf(body, "assignment_group", cfg.AssignmentGroup)
	setIf(body, "category", cfg.Category)
	var out struct {
		Result snIncident `json:"result"`
	}
	if err := c.doJSON(ctx, cfg, http.MethodPost, "/api/now/table/incident?sysparm_exclude_reference_link=true&sysparm_fields="+incidentFields, body, &out); err != nil {
		return incident.Ref{}, err
	}
	if out.Result.SysID == "" {
		return incident.Ref{}, fmt.Errorf("%w: ServiceNow created the incident but returned no sys_id", incident.ErrRetryable)
	}
	if out.Result.CorrelationID != ck {
		return c.ref(cfg, out.Result), operatorf("ServiceNow created %s but did not store correlation_id; grant the integration user write access to incident.correlation_id or duplicates will follow", sanitize(out.Result.Number))
	}
	return c.ref(cfg, out.Result), nil
}

// Update appends a work note, which is internal-only and never mailed to the caller.
func (c *Client) Update(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	if cfg.Mode == modeEvent {
		_, err := c.sendEvent(ctx, cfg, ev, cfg.Severity[ev.Severity].Severity)
		return err
	}
	return c.patch(ctx, cfg, ref.ExternalID, map[string]string{"work_notes": describe(ev)})
}

// Resolve sets state 6 with the close_code and close_notes the data policy makes mandatory; a
// rejection names close_code because a tenant-edited choice list is the usual cause.
func (c *Client) Resolve(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	if cfg.Mode == modeEvent {
		_, err := c.sendEvent(ctx, cfg, ev, "0")
		return err
	}
	notes := "Recovered in McHarbor."
	if ev.Message != "" {
		notes += " " + ev.Message
	}
	err = c.patch(ctx, cfg, ref.ExternalID, map[string]string{"state": "6", "close_code": cfg.CloseCode, "close_notes": notes})
	if isStatus(err, http.StatusBadRequest) {
		return fmt.Errorf("%w; check that close_code %q is an active Resolution code on this instance", err, cfg.CloseCode)
	}
	return err
}

func (c *Client) findIncident(ctx context.Context, cfg snConfig, ck string) (snIncident, bool, error) {
	q := "correlation_id=" + ck + "^correlation_display=" + correlationDisplay + "^active=true"
	if cfg.ReopenMinutes > 0 {
		q += fmt.Sprintf("^NQcorrelation_id=%s^correlation_display=%s^state=6^resolved_at>=javascript:gs.minutesAgoStart(%d)", ck, correlationDisplay, cfg.ReopenMinutes)
	}
	v := url.Values{"sysparm_query": {q}, "sysparm_fields": {incidentFields}, "sysparm_exclude_reference_link": {"true"}, "sysparm_limit": {"1"}}
	var out struct {
		Result []snIncident `json:"result"`
	}
	if err := c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/incident?"+v.Encode(), nil, &out); err != nil {
		return snIncident{}, false, err
	}
	if len(out.Result) == 0 {
		return snIncident{}, false, nil
	}
	return out.Result[0], true, nil
}

func (c *Client) patch(ctx context.Context, cfg snConfig, sysID string, body map[string]string) error {
	if !safeID.MatchString(sysID) {
		return operatorf("incident reference %q is not a ServiceNow sys_id", sanitize(sysID))
	}
	return c.doJSON(ctx, cfg, http.MethodPatch, "/api/now/table/incident/"+sysID+"?sysparm_fields=sys_id,state", body, nil)
}

func (c *Client) ref(cfg snConfig, i snIncident) incident.Ref {
	return incident.Ref{ExternalID: i.SysID, Number: i.Number, URL: cfg.BaseURL + "/nav_to.do?uri=incident.do?sys_id=" + i.SysID}
}

// Send opens a one-off incident for callers outside the incident lifecycle, under a random
// correlation key so two notifications never merge into one ticket.
func (c *Client) Send(ctx context.Context, raw map[string]string, msg plugin.NotificationMessage) error {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return fmt.Errorf("comm-servicenow: random key: %w", err)
	}
	sev := incident.SeverityInfo
	switch strings.ToLower(msg.Level) {
	case "error", "critical":
		sev = incident.SeverityCritical
	case "warning":
		sev = incident.SeverityWarning
	}
	title := truncate(msg.Title, maxSummary)
	if title == "" {
		title = "McHarbor notification"
	}
	body := msg.Message
	if strings.TrimSpace(body) == "" {
		body = title
	}
	_, err := c.Open(ctx, raw, incident.Event{
		DedupKey: "notice:" + hex.EncodeToString(key[:]), State: incident.StateFiring, Severity: sev,
		Title: title, Message: body, Source: "notification", OccurredAt: c.now(),
	})
	return err
}
