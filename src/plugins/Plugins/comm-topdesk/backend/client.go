// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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
// nil, because following one would carry the application token to whatever host the URL names.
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

// ref builds the host's link to an incident, with the long-standing TOPdesk deep link.
func (cfg tdConfig) ref(inc tdIncident) incident.Ref {
	return incident.Ref{ExternalID: inc.ID, Number: inc.Number, URL: cfg.BaseURL + "/tas/secure/incident?action=show&unid=" + url.QueryEscape(inc.ID)}
}

// find runs one FIQL search. A 204 means no match and leaves the slice empty.
func (c *Client) find(ctx context.Context, cfg tdConfig, fiql, sort string, size int) ([]tdIncident, error) {
	q := url.Values{}
	q.Set("query", fiql)
	q.Set("fields", incidentFields)
	q.Set("pageSize", strconv.Itoa(size))
	q.Set("dateFormat", "iso8601")
	if sort != "" {
		q.Set("sort", sort)
	}
	var out []tdIncident
	if _, err := c.do(ctx, cfg, http.MethodGet, "/incidents?"+q.Encode(), nil, &out); err != nil {
		return nil, fmt.Errorf("search incidents: %w", err)
	}
	return out, nil
}

// findLive returns the open incident carrying ext. Some tenants reject FIQL on externalNumber
// with a 400; the fallback lists recent open incidents and matches client-side, so a tenant
// without it still gets idempotent creates.
func (c *Client) findLive(ctx context.Context, cfg tdConfig, ext string) (*tdIncident, error) {
	rows, err := c.find(ctx, cfg, `externalNumber=="`+ext+`";closed==false`, "", 2)
	if err != nil && isStatus(err, http.StatusBadRequest) {
		rows, err = c.find(ctx, cfg, "closed==false", "creationDate:desc", 200)
		kept := rows[:0]
		for _, r := range rows {
			if r.ExternalNumber == ext {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// Open is idempotent on the hashed externalNumber: it returns a live incident carrying it,
// reopens a recently closed one inside the window, and only then creates. It never creates after
// a failed search, because a lost 201 is then recovered by the next attempt's search.
func (c *Client) Open(ctx context.Context, raw map[string]string, ev incident.Event) (incident.Ref, error) {
	if err := ev.Validate(); err != nil {
		return incident.Ref{}, err
	}
	cfg, err := parseConfig(raw)
	if err != nil {
		return incident.Ref{}, err
	}
	ext := ExternalNumber(ev.DedupKey)
	live, err := c.findLive(ctx, cfg, ext)
	if err != nil {
		return incident.Ref{}, err
	}
	if live != nil {
		return cfg.ref(*live), nil
	}
	if cfg.ReopenMinutes > 0 {
		if ref, ok, err := c.reopenRecent(ctx, cfg, ext, ev); err != nil || ok {
			return ref, err
		}
	}
	var created tdIncident
	if _, err := c.do(ctx, cfg, http.MethodPost, "/incidents", cfg.createBody(ev, ext), &created); err != nil {
		if errors.Is(err, incident.ErrNotFound) {
			return incident.Ref{}, operatorf("TOPdesk could not find a referenced item (operator group, caller, category or status name); check the channel settings")
		}
		return incident.Ref{}, fmt.Errorf("create incident: %w", err)
	}
	if created.ID == "" {
		return incident.Ref{}, fmt.Errorf("%w: TOPdesk created the incident but returned no id", incident.ErrRetryable)
	}
	return cfg.ref(created), nil
}

// reopenRecent reopens the newest closed incident carrying ext when it closed inside the window.
// The window is compared client-side against closedDate, which avoids FIQL date syntax. A tenant
// that rejects the query simply gets a new incident.
func (c *Client) reopenRecent(ctx context.Context, cfg tdConfig, ext string, ev incident.Event) (incident.Ref, bool, error) {
	rows, err := c.find(ctx, cfg, `externalNumber=="`+ext+`";closed==true`, "closedDate:desc", 1)
	if err != nil {
		if isStatus(err, http.StatusBadRequest) {
			return incident.Ref{}, false, nil
		}
		return incident.Ref{}, false, err
	}
	if len(rows) == 0 {
		return incident.Ref{}, false, nil
	}
	closedAt, perr := time.Parse(time.RFC3339, rows[0].ClosedDate)
	if perr != nil || c.now().Sub(closedAt) > time.Duration(cfg.ReopenMinutes)*time.Minute {
		return incident.Ref{}, false, nil
	}
	body := map[string]any{
		"closed": false, "completed": false,
		"action": htmlText("McHarbor: the condition fired again.\n" + ev.Message), "actionInvisibleForCaller": cfg.Invisible,
	}
	if cfg.ReopenStatus != "" {
		body["processingStatus"] = tdName{Name: cfg.ReopenStatus}
	}
	if err := c.patch(ctx, cfg, rows[0].ID, body); err != nil {
		return incident.Ref{}, false, fmt.Errorf("reopen incident: %w", err)
	}
	return cfg.ref(rows[0]), true, nil
}

// createBody builds the operator-side create payload. Searchlist values go by name so no tenant
// UUID enters McHarbor config; the operator group is the one reference the API takes only by id.
func (cfg tdConfig) createBody(ev incident.Event, ext string) map[string]any {
	req := ev.Message
	if ev.Link != "" {
		req += "\n\n" + ev.Link
	}
	if ev.EnvironmentName != "" {
		req += "\nEnvironment: " + ev.EnvironmentName
	}
	b := map[string]any{
		"briefDescription": truncateRunes(ev.Title, briefMax),
		"request":          htmlText(req),
		"externalNumber":   ext,
	}
	if cfg.CallerEmail != "" {
		b["callerLookup"] = map[string]string{"email": cfg.CallerEmail}
	} else {
		b["caller"] = map[string]string{"dynamicName": truncateRunes(cfg.CallerName, 109)}
	}
	if cfg.OperatorGroup != "" {
		b["operatorGroup"] = map[string]string{"id": cfg.OperatorGroup}
	}
	lv := cfg.Levels[ev.Severity]
	for k, v := range map[string]string{
		"entryType": cfg.EntryType, "callType": cfg.CallType, "category": cfg.Category, "subcategory": cfg.Subcategory,
		"impact": lv.Impact, "urgency": lv.Urgency, "priority": lv.Priority,
	} {
		if v != "" {
			b[k] = tdName{Name: v}
		}
	}
	return b
}

// Update appends one action to the progress trail, hidden from the caller by default so a repeat
// alert never mails the requester.
func (c *Client) Update(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	body := map[string]any{"action": htmlText(ev.Title + "\n" + ev.Message), "actionInvisibleForCaller": cfg.Invisible}
	return c.patch(ctx, cfg, ref.ExternalID, body)
}

// Resolve completes and closes the incident; a rejection on an incident the desk already closed
// counts as success, because the desired end state is already true.
func (c *Client) Resolve(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	body := map[string]any{
		"action": htmlText("McHarbor: the condition recovered.\n" + ev.Message), "actionInvisibleForCaller": cfg.Invisible,
		"completed": true, "closed": true,
	}
	if cfg.ClosureCode != "" {
		body["closureCode"] = tdName{Name: cfg.ClosureCode}
	}
	if cfg.ResolvedStatus != "" {
		body["processingStatus"] = tdName{Name: cfg.ResolvedStatus}
	}
	err = c.patch(ctx, cfg, ref.ExternalID, body)
	if err == nil || !errors.Is(err, incident.ErrOperatorMessage) {
		return err
	}
	if cur, gerr := c.get(ctx, cfg, ref.ExternalID); gerr == nil && cur.Closed {
		return nil
	}
	return err
}

// patch sends one PATCH. TOPdesk also answers 404 when a body names an id or name that does not
// exist, so a 404 orphans the link only when re-reading the incident 404s as well.
func (c *Client) patch(ctx context.Context, cfg tdConfig, id string, body map[string]any) error {
	if strings.TrimSpace(id) == "" {
		return operatorf("the incident reference has no TOPdesk id")
	}
	_, err := c.do(ctx, cfg, http.MethodPatch, "/incidents/id/"+url.PathEscape(id), body, nil)
	if err == nil || !errors.Is(err, incident.ErrNotFound) {
		return err
	}
	if _, gerr := c.get(ctx, cfg, id); errors.Is(gerr, incident.ErrNotFound) {
		return gerr
	}
	return operatorf("TOPdesk could not find a referenced item (closure code or processing status name); check the channel settings")
}

func (c *Client) get(ctx context.Context, cfg tdConfig, id string) (tdIncident, error) {
	var inc tdIncident
	path := "/incidents/id/" + url.PathEscape(id) + "?fields=" + incidentFields + "&dateFormat=iso8601"
	if _, err := c.do(ctx, cfg, http.MethodGet, path, nil, &inc); err != nil {
		return tdIncident{}, fmt.Errorf("read incident: %w", err)
	}
	return inc, nil
}

func isStatus(err error, code int) bool {
	var se *statusError
	return errors.As(err, &se) && se.Code == code
}

// Send turns a plain notification into a first-line incident; the minute-bucketed dedup key
// makes a host retry of the same message land on the same incident.
func (c *Client) Send(ctx context.Context, raw map[string]string, msg plugin.NotificationMessage) error {
	if strings.TrimSpace(msg.Title) == "" && strings.TrimSpace(msg.Message) == "" {
		return operatorf("empty notification")
	}
	sev := incident.SeverityInfo
	switch strings.ToLower(msg.Level) {
	case "error", "critical":
		sev = incident.SeverityCritical
	case "warning":
		sev = incident.SeverityWarning
	}
	title := strings.TrimSpace(msg.Title)
	if title == "" {
		title = truncateRunes(msg.Message, briefMax)
	}
	bucket := c.now().UTC().Truncate(time.Minute).Format(time.RFC3339)
	ev := incident.Event{
		DedupKey: "msg:" + hashKey(title+"|"+msg.Message+"|"+bucket, 64), State: incident.StateFiring, Severity: sev,
		Title: title, Message: msg.Message, Source: "notification", OccurredAt: c.now(),
	}
	if _, err := c.Open(ctx, raw, ev); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	return nil
}
