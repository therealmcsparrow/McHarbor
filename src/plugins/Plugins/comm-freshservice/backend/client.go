// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// Client is stateless apart from its transport and clock, which tests replace.
type Client struct {
	hc  *http.Client
	now func() time.Time
}

// NewClient returns a Client on hc, or on a guarded transport that refuses redirects when hc is
// nil, because following one would carry the API key to whatever host the account names.
func NewClient(hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{
			Timeout:       35 * time.Second,
			Transport:     guardedTransport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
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

type fsTicket struct {
	ID          int    `json:"id"`
	Status      int    `json:"status"`
	ResponderID *int64 `json:"responder_id"`
	UpdatedAt   string `json:"updated_at"`
}

// liveQuery is the dedup filter: the correlation token on a ticket that is still open, pending or
// in an admin-defined in-progress status. The token is [a-z0-9] only, so no alert text enters it.
func liveQuery(cfg fsConfig, tok string) string {
	field := "tag"
	if cfg.CorrelationMode == "custom_field" {
		field = cfg.CorrelationField
	}
	ids := make([]int, 0, len(cfg.AckStatus))
	for id := range cfg.AckStatus {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	states := []string{"status:2", "status:3"}
	for _, id := range ids {
		states = append(states, "status:"+strconv.Itoa(id))
	}
	return `"` + field + `:'` + tok + `' AND (` + strings.Join(states, " OR ") + `)"`
}

func filterPath(query string) string {
	return "/api/v2/tickets/filter?query=" + url.QueryEscape(query)
}

// Open searches the correlation tag or field before creating and never creates after a failed
// search, because a filter error is usually a config problem that would otherwise flood tickets.
func (c *Client) Open(ctx context.Context, raw map[string]string, ev incident.Event) (incident.Ref, error) {
	if err := ev.Validate(); err != nil {
		return incident.Ref{}, err
	}
	cfg, err := parseConfig(raw)
	if err != nil {
		return incident.Ref{}, err
	}
	tok := token(ev.DedupKey)
	var found struct {
		Tickets []fsTicket `json:"tickets"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, filterPath(liveQuery(cfg, tok)), nil, &found); err != nil {
		var se *statusError
		if errors.As(err, &se) && se.Code == http.StatusBadRequest {
			return incident.Ref{}, fmt.Errorf("%w; if the tag filter is not supported on this account, set correlation_mode to custom_field", err)
		}
		return incident.Ref{}, err
	}
	if len(found.Tickets) > 0 {
		return c.ref(cfg, found.Tickets[0].ID), nil
	}
	if cfg.ReopenMinutes > 0 {
		id, ok, err := c.findRecentlyResolved(ctx, cfg, tok)
		if err != nil {
			return incident.Ref{}, err
		}
		if ok {
			if err := c.do(ctx, cfg, http.MethodPut, "/api/v2/tickets/"+strconv.Itoa(id), map[string]int{"status": 2}, nil); err != nil {
				return incident.Ref{}, err
			}
			return c.ref(cfg, id), c.note(ctx, cfg, id, "<p>Re-fired in McHarbor.</p>"+render(ev))
		}
	}
	sev := cfg.Severity[ev.Severity]
	body := map[string]any{
		"subject": truncate(ev.Title, maxSubjectRunes), "description": render(ev), "email": cfg.RequesterEmail,
		"priority": sev.Priority, "urgency": sev.Urgency, "impact": sev.Impact, "status": 2,
		"source": cfg.SourceID, "type": "Incident", "tags": []string{"mcharbor", tok},
	}
	if cfg.GroupID > 0 {
		body["group_id"] = cfg.GroupID
	}
	if cfg.Category != "" {
		body["category"] = cfg.Category
	}
	if cfg.CorrelationMode == "custom_field" {
		body["custom_fields"] = map[string]string{cfg.CorrelationField: tok}
	}
	var out struct {
		Ticket fsTicket `json:"ticket"`
	}
	if err := c.do(ctx, cfg, http.MethodPost, "/api/v2/tickets", body, &out); err != nil {
		return incident.Ref{}, err
	}
	if out.Ticket.ID == 0 {
		return incident.Ref{}, fmt.Errorf("%w: Freshservice created the ticket but returned no id", incident.ErrRetryable)
	}
	return c.ref(cfg, out.Ticket.ID), nil
}

// findRecentlyResolved looks for a resolved ticket carrying the token whose updated_at is inside
// the reopen window. The filter compares whole days, so the query starts one day early and the
// exact window is applied to the returned timestamps.
func (c *Client) findRecentlyResolved(ctx context.Context, cfg fsConfig, tok string) (int, bool, error) {
	field := "tag"
	if cfg.CorrelationMode == "custom_field" {
		field = cfg.CorrelationField
	}
	window := time.Duration(cfg.ReopenMinutes) * time.Minute
	since := c.now().Add(-window).UTC().AddDate(0, 0, -1).Format("2006-01-02")
	query := `"` + field + `:'` + tok + `' AND status:4 AND updated_at:>'` + since + `'"`
	var res struct {
		Tickets []fsTicket `json:"tickets"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, filterPath(query), nil, &res); err != nil {
		return 0, false, err
	}
	var best int
	var bestAt time.Time
	for _, t := range res.Tickets {
		at, err := time.Parse(time.RFC3339, t.UpdatedAt)
		if err != nil || t.ID == 0 || c.now().Sub(at) > window || !at.After(bestAt) {
			continue
		}
		best, bestAt = t.ID, at
	}
	return best, best != 0, nil
}

// Update adds a private note, which agents see and requesters do not, so repeat alerts never
// email the requester.
func (c *Client) Update(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	id, err := ticketID(ref)
	if err != nil {
		return err
	}
	return c.note(ctx, cfg, id, render(ev))
}

// Resolve writes the recovery note first and then sets status 4 with resolve_fields merged in,
// so the reason survives even when an account-specific mandatory field rejects the status change.
func (c *Client) Resolve(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	id, err := ticketID(ref)
	if err != nil {
		return err
	}
	if err := c.note(ctx, cfg, id, "<p>Recovered in McHarbor.</p>"+render(ev)); err != nil {
		return err
	}
	body := map[string]any{}
	for k, v := range cfg.ResolveFields {
		body[k] = v
	}
	body["status"] = 4
	return c.do(ctx, cfg, http.MethodPut, "/api/v2/tickets/"+strconv.Itoa(id), body, nil)
}

func (c *Client) note(ctx context.Context, cfg fsConfig, id int, htmlBody string) error {
	return c.do(ctx, cfg, http.MethodPost, "/api/v2/tickets/"+strconv.Itoa(id)+"/notes", map[string]any{"body": htmlBody, "private": true}, nil)
}

func ticketID(ref incident.Ref) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(ref.ExternalID))
	if err != nil || id <= 0 {
		return 0, operatorf("ticket reference %q is not a Freshservice ticket id", ref.ExternalID)
	}
	return id, nil
}

func (c *Client) ref(cfg fsConfig, id int) incident.Ref {
	s := strconv.Itoa(id)
	return incident.Ref{ExternalID: s, Number: "#INC-" + s, URL: cfg.BaseURL + "/a/tickets/" + s}
}

// Send opens a ticket for callers outside the incident lifecycle, under a random correlation key
// so two notifications never merge into one ticket.
func (c *Client) Send(ctx context.Context, raw map[string]string, msg plugin.NotificationMessage) error {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return fmt.Errorf("comm-freshservice: random key: %w", err)
	}
	sev := incident.SeverityInfo
	switch strings.ToLower(msg.Level) {
	case "error", "critical":
		sev = incident.SeverityCritical
	case "warning":
		sev = incident.SeverityWarning
	}
	title := truncate(msg.Title, maxSubjectRunes)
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
