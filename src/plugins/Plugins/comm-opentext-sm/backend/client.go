// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	dedupPageSize = 200
	dedupMaxPages = 5
)

// Client is the OpenText Service Management adapter; it is stateless apart from the session-token
// cache, which exists because every login costs an identity-service round trip.
type Client struct {
	hc     *http.Client
	tokens *tokenCache
	now    func() time.Time
}

var (
	_ plugin.NotificationAdapterClient = (*Client)(nil)
	_ incident.LifecycleClient         = (*Client)(nil)
	_ incident.WebhookParser           = (*Client)(nil)
	_ incident.Poller                  = (*Client)(nil)
)

// NewClient returns a Client on hc, or on a guarded transport that refuses redirects when hc is
// nil, because following one would carry the login to whatever host the tenant names.
func NewClient(hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{
			Timeout:       35 * time.Second,
			Transport:     guardedTransport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
		}
	}
	return &Client{hc: hc, tokens: &tokenCache{m: map[string]cachedToken{}}, now: time.Now}
}

func cesURL(cfg smConfig, suffix string) string {
	return cfg.BaseURL + "/rest/" + url.PathEscape(cfg.TenantID) + "/ces" + suffix
}

// call sends one CES request. A rejected session drops the cached token, logs in once and retries
// once; a second rejection means the user's roles are wrong, not the token.
func (c *Client) call(ctx context.Context, cfg smConfig, method, suffix string, body, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := c.token(ctx, cfg)
		if err != nil {
			return err
		}
		err = c.doJSON(ctx, cfg, method, cesURL(cfg, suffix), body, out, cookieAuth(tok))
		switch {
		case errors.Is(err, errForbidden):
			return operatorf("the integration user is not the Authorized User of external system %q", sanitize(cfg.ExternalSystem))
		case errors.Is(err, errUnauthorized):
			c.forget(cfg)
		default:
			return err
		}
	}
	return operatorf("the session was rejected twice after a fresh login; check the integration user's roles and that it is the Authorized User of external system %q", sanitize(cfg.ExternalSystem))
}

type cesEntity struct {
	EntityType    string         `json:"entity_type"`
	Properties    map[string]any `json:"properties"`
	ExtProperties map[string]any `json:"ext_properties,omitempty"`
	Comments      []cesComment   `json:"Comments,omitempty"`
}

type cesComment struct {
	Name        string `json:"Name"`
	Body        string `json:"Body"`
	CreatedTime string `json:"CreatedTime"`
}

type cesRequest struct {
	Entities []cesEntity `json:"entities"`
}

type cesPostResponse struct {
	Entities []struct {
		Entity struct {
			Properties map[string]any `json:"properties"`
		} `json:"entity"`
		CompletionStatus string          `json:"completion_status"`
		ErrorDetails     json.RawMessage `json:"errorDetails"`
	} `json:"entities"`
	Meta struct {
		CompletionStatus string `json:"completion_status"`
	} `json:"meta"`
}

type cesRecord struct {
	Properties    map[string]any `json:"properties"`
	ExtProperties map[string]any `json:"ext_properties"`
}

type cesGetResponse struct {
	Entities []cesRecord `json:"entities"`
	Meta     struct {
		CompletionStatus string `json:"completion_status"`
		TotalCount       int    `json:"total_count"`
	} `json:"meta"`
}

func (c *Client) ticketURL(cfg smConfig, id string) string {
	return cfg.BaseURL + "/saw/Incident/" + url.PathEscape(id) + "/general?TENANTID=" + url.QueryEscape(cfg.TenantID)
}

func (c *Client) ref(cfg smConfig, id string) incident.Ref {
	return incident.Ref{ExternalID: id, Number: id, URL: c.ticketURL(cfg, id)}
}

// incidentID accepts only digits, because the id is spliced into a URL path.
func incidentID(ref incident.Ref) (string, error) {
	id := strings.TrimSpace(ref.ExternalID)
	if !digits.MatchString(id) {
		return "", operatorf("incident reference %q is not an OpenText Service Management incident id", sanitize(ref.ExternalID))
	}
	return id, nil
}

// post writes one entity. HTTP 200 with completion_status FAILED is a permanent refusal carrying
// the vendor's message, never a Ref without an id.
func (c *Client) post(ctx context.Context, cfg smConfig, ent cesEntity) (string, error) {
	var resp cesPostResponse
	if err := c.call(ctx, cfg, http.MethodPost, "", cesRequest{Entities: []cesEntity{ent}}, &resp); err != nil {
		return "", err
	}
	if len(resp.Entities) == 0 || resp.Entities[0].CompletionStatus != "OK" {
		detail := "no entity result"
		if len(resp.Entities) > 0 {
			detail = vendorText(resp.Entities[0].ErrorDetails, cfg.secrets()...)
		}
		return "", operatorf("OpenText Service Management refused the incident: %s", detail)
	}
	id := str(resp.Entities[0].Entity.Properties, "Id")
	if id == "" && ent.ExtProperties["Operation"] == "Create" {
		return "", operatorf("OpenText Service Management returned no incident Id")
	}
	return id, nil
}

// findOpen looks for a non-terminal incident carrying extID. CES cannot filter by ExternalId, so
// it pages the external system's recent records and matches client-side, which is what makes an
// outbox retry after a lost create response safe.
func (c *Client) findOpen(ctx context.Context, cfg smConfig, extID string) (string, error) {
	since := c.now().Add(-time.Duration(cfg.LookbackHours) * time.Hour).UnixMilli()
	for page := 0; page < dedupMaxPages; page++ {
		q := url.Values{}
		q.Set("type", "Incident")
		q.Set("system", cfg.ExternalSystem)
		q.Set("time", fmt.Sprint(since))
		q.Set("layout", "Id,Status,PhaseId")
		q.Set("skip", fmt.Sprint(page*dedupPageSize))
		q.Set("size", fmt.Sprint(dedupPageSize))
		var resp cesGetResponse
		if err := c.call(ctx, cfg, http.MethodGet, "?"+q.Encode(), nil, &resp); err != nil {
			return "", fmt.Errorf("comm-opentext-sm: dedup lookup: %w", err)
		}
		for _, r := range resp.Entities {
			if str(r.ExtProperties, "ExternalId") != extID {
				continue
			}
			if mapRemote(str(r.Properties, "Status"), str(r.Properties, "PhaseId")).Terminal() {
				continue
			}
			return str(r.Properties, "Id"), nil
		}
		if (page+1)*dedupPageSize >= resp.Meta.TotalCount {
			return "", nil
		}
	}
	return "", nil
}

// Open creates the incident unless one for the same DedupKey is still open.
func (c *Client) Open(ctx context.Context, raw map[string]string, ev incident.Event) (incident.Ref, error) {
	if err := ev.Validate(); err != nil {
		return incident.Ref{}, err
	}
	cfg, err := parseConfig(raw)
	if err != nil {
		return incident.Ref{}, err
	}
	extID := externalID(ev.DedupKey)
	existing, err := c.findOpen(ctx, cfg, extID)
	if err != nil {
		return incident.Ref{}, err
	}
	if existing != "" {
		return c.ref(cfg, existing), nil
	}
	sev := cfg.Severity[ev.Severity]
	props := map[string]any{
		"DisplayLabel":               truncate(ev.Title, maxLabelRunes),
		"Description":                htmlBody(ev),
		"ImpactScope":                sev.ImpactScope,
		"Urgency":                    sev.Urgency,
		"RegisteredForActualService": cfg.ServiceID,
	}
	if cfg.GroupID != "" {
		props["ServiceDeskGroup"] = cfg.GroupID
	}
	id, err := c.post(ctx, cfg, cesEntity{
		EntityType: "Incident",
		Properties: props,
		ExtProperties: map[string]any{
			"ExternalSystem": cfg.ExternalSystem, "Operation": "Create", "ExternalId": extID,
			"ExternalEntityType": "Incident", "ExternalStatus": string(ev.State), "URL": ev.Link,
		},
	})
	if err != nil {
		return incident.Ref{}, err
	}
	return c.ref(cfg, id), nil
}

// Update appends a comment and nothing else, so an agent's edits to fields are never overwritten.
func (c *Client) Update(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, id, err := c.target(raw, ref)
	if err != nil {
		return err
	}
	_, err = c.post(ctx, cfg, c.updateEntity(cfg, map[string]any{"Id": id}, ev))
	return err
}

// Resolve moves the incident to resolve_phase (Review unless configured) with the tenant's
// completion code, because OpenText requires CompletionCode and Solution to leave the work phases.
func (c *Client) Resolve(ctx context.Context, raw map[string]string, ref incident.Ref, ev incident.Event) error {
	cfg, id, err := c.target(raw, ref)
	if err != nil {
		return err
	}
	props := map[string]any{
		"Id": id, "PhaseId": cfg.ResolvePhase, "CompletionCode": cfg.CompletionCode,
		"Solution": "<p>" + html.EscapeString("Resolved automatically by McHarbor: "+ev.Message) + "</p>",
	}
	_, err = c.post(ctx, cfg, c.updateEntity(cfg, props, ev))
	return err
}

func (c *Client) target(raw map[string]string, ref incident.Ref) (smConfig, string, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return smConfig{}, "", err
	}
	id, err := incidentID(ref)
	return cfg, id, err
}

func (c *Client) updateEntity(cfg smConfig, props map[string]any, ev incident.Event) cesEntity {
	return cesEntity{
		EntityType: "Incident",
		Properties: props,
		Comments:   []cesComment{{Name: "McHarbor", Body: commentBody(ev), CreatedTime: c.now().UTC().Format(time.RFC3339)}},
		ExtProperties: map[string]any{
			"ExternalSystem": cfg.ExternalSystem, "Operation": "Update",
			"ExternalId": externalID(ev.DedupKey), "ExternalEntityType": "Incident", "ExternalStatus": string(ev.State),
		},
	}
}

// Send opens a one-shot incident for a plain notification, under a random key so two
// notifications never merge into one incident; OpenText has no message-only channel.
func (c *Client) Send(ctx context.Context, raw map[string]string, msg plugin.NotificationMessage) error {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return fmt.Errorf("comm-opentext-sm: random key: %w", err)
	}
	sev := incident.SeverityInfo
	switch strings.ToLower(msg.Level) {
	case "error", "critical":
		sev = incident.SeverityCritical
	case "warning":
		sev = incident.SeverityWarning
	}
	title := truncate(msg.Title, maxLabelRunes)
	if title == "" {
		title = truncate(msg.Message, 80)
	}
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
