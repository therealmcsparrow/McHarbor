// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const secretHeader = "X-McHarbor-Secret"

var (
	errBadWebhook = errors.New("comm-topdesk: webhook rejected")
	numberPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,39}$`)
)

// VerifyWebhook compares the action sequence's static secret header in constant time; TOPdesk
// cannot sign requests, so the header plus the host's URL token are the whole authentication.
func (c *Client) VerifyWebhook(raw map[string]string, header http.Header, _ []byte) error {
	want, got := raw["_webhook_secret"], header.Get(secretHeader)
	if want == "" || got == "" {
		return errBadWebhook
	}
	a, b := sha256.Sum256([]byte(want)), sha256.Sum256([]byte(got))
	if subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
		return errBadWebhook
	}
	return nil
}

// ParseWebhook trusts only the incident number from the body and re-reads the incident, so a
// template mistake or a forged body can never set a state TOPdesk does not hold. The number is
// pattern-checked because it becomes a URL path segment.
func (c *Client) ParseWebhook(ctx context.Context, raw map[string]string, _ http.Header, body []byte) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	var in struct {
		Number string `json:"number"`
	}
	if err := json.Unmarshal(body, &in); err != nil || !numberPattern.MatchString(in.Number) {
		return nil, operatorf(`the webhook body must be {"number":"<incident number>"}`)
	}
	var inc tdIncident
	path := "/incidents/number/" + url.PathEscape(in.Number) + "?fields=" + incidentFields + "&dateFormat=iso8601"
	if _, err := c.do(ctx, cfg, http.MethodGet, path, nil, &inc); err != nil {
		if errors.Is(err, incident.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return []incident.RemoteStatus{c.status(cfg, inc)}, nil
}

// status converts an incident read through the API into the host's report. DedupKey stays empty:
// the host matches on the external id, and the hashed externalNumber cannot be reversed.
func (c *Client) status(cfg tdConfig, inc tdIncident) incident.RemoteStatus {
	state, assignee := remoteState(inc, cfg.AckStatus)
	updated, err := time.Parse(time.RFC3339, inc.ModificationDate)
	if err != nil {
		updated = c.now().UTC()
	}
	return incident.RemoteStatus{Ref: cfg.ref(inc), State: state, Assignee: assignee, UpdatedAt: updated}
}
