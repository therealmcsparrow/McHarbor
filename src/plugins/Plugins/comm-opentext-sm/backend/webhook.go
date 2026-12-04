// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

var errBadWebhook = errors.New("comm-opentext-sm: webhook rejected")

var tagPattern = regexp.MustCompile(`<[^>]*>`)

// VerifyWebhook compares the static shared secret in constant time, because Integration Studio
// can only send fixed headers and cannot sign the body. An unset secret fails closed.
func (c *Client) VerifyWebhook(raw map[string]string, h http.Header, _ []byte) error {
	want := raw["_webhook_secret"]
	got := h.Get("X-McHarbor-Secret")
	if want == "" || got == "" || subtle.ConstantTimeCompare([]byte(want), []byte(got)) != 1 {
		return errBadWebhook
	}
	return nil
}

type webhookBody struct {
	ID             string `json:"Id"`
	Status         string `json:"Status"`
	PhaseID        string `json:"PhaseId"`
	Assignee       string `json:"Assignee"`
	Solution       string `json:"Solution"`
	LastUpdateTime string `json:"LastUpdateTime"`
}

// ParseWebhook turns one Integration Studio post into one status; the host, not the plugin,
// decides whether the Id belongs to a live link. There is no replay window because the body
// carries no send time, and a replayed status sets the same state again.
func (c *Client) ParseWebhook(_ context.Context, raw map[string]string, _ http.Header, body []byte) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	var b webhookBody
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, operatorf("webhook payload is not JSON")
	}
	id, err := incidentID(incident.Ref{ExternalID: b.ID})
	if err != nil {
		return nil, operatorf("webhook Id is missing or not numeric")
	}
	return []incident.RemoteStatus{{
		Ref:       c.ref(cfg, id),
		State:     mapRemote(b.Status, b.PhaseID),
		Assignee:  truncate(b.Assignee, 200),
		Note:      truncate(strings.TrimSpace(tagPattern.ReplaceAllString(b.Solution, "")), 500),
		UpdatedAt: millis(b.LastUpdateTime, c.now()),
	}}, nil
}
