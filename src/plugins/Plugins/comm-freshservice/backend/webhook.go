// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

var errBadWebhook = errors.New("comm-freshservice: webhook rejected")

// webhookUser is the fixed Basic username the Trigger Webhook action is configured with.
const webhookUser = "mcharbor"

// VerifyWebhook checks the Basic credentials the Trigger Webhook action sends; Freshservice does
// not sign deliveries, so this plus the host URL token is the whole authentication.
func (c *Client) VerifyWebhook(raw map[string]string, h http.Header, _ []byte) error {
	secret := raw["_webhook_secret"]
	u, p, ok := (&http.Request{Header: h}).BasicAuth()
	if secret == "" || !ok {
		return errBadWebhook
	}
	userOK := subtle.ConstantTimeCompare([]byte(u), []byte(webhookUser))
	passOK := subtle.ConstantTimeCompare([]byte(p), []byte(secret))
	if userOK&passOK != 1 {
		return errBadWebhook
	}
	return nil
}

// ParseWebhook reads the Automator payload; status arrives as a display name from placeholders
// but may be numeric when the admin edits the template, so both forms are accepted. A ticket
// whose tag list is present and lacks mcharbor is not ours and is dropped.
func (c *Client) ParseWebhook(_ context.Context, raw map[string]string, _ http.Header, body []byte) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	var p struct {
		TicketID string `json:"ticket_id"`
		Status   string `json:"status"`
		Agent    string `json:"agent"`
		Tags     string `json:"tags"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, operatorf("webhook payload is not JSON")
	}
	if tags := strings.TrimSpace(p.Tags); tags != "" && !hasTag(tags, "mcharbor") {
		return nil, nil
	}
	id, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(p.TicketID), "#INC-"))
	if err != nil || id <= 0 {
		return nil, operatorf("webhook ticket_id is not numeric")
	}
	statusID, ok := mapStatusName(p.Status)
	if !ok {
		if statusID, err = strconv.Atoi(strings.TrimSpace(p.Status)); err != nil {
			return nil, operatorf("webhook status %q is not recognised", sanitize(p.Status))
		}
	}
	return []incident.RemoteStatus{{Ref: c.ref(cfg, id), State: mapStatus(cfg, statusID), Assignee: strings.TrimSpace(p.Agent), UpdatedAt: c.now().UTC()}}, nil
}

func hasTag(list, tag string) bool {
	for _, t := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}
