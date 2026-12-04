// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const webhookSkew = 5 * time.Minute

var errBadSignature = errors.New("comm-servicenow: webhook signature rejected")

// VerifyWebhook checks the Business Rule's HMAC-SHA256 over "timestamp.body" in constant time and
// refuses timestamps more than five minutes from now so a captured request cannot be replayed.
// With verify_signature off (Flow Designer cannot sign) the host's URL token is the only check.
func (c *Client) VerifyWebhook(raw map[string]string, h http.Header, body []byte) error {
	if strings.TrimSpace(raw["verify_signature"]) == "false" {
		return nil
	}
	secret := raw["_webhook_secret"]
	if secret == "" {
		return errBadSignature
	}
	ts := h.Get("X-McHarbor-Timestamp")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return errBadSignature
	}
	if d := c.now().Sub(time.Unix(sec, 0)); d > webhookSkew || d < -webhookSkew {
		return errBadSignature
	}
	given, err := base64.StdEncoding.DecodeString(h.Get("X-McHarbor-Signature"))
	if err != nil || len(given) == 0 {
		return errBadSignature
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	if !hmac.Equal(given, m.Sum(nil)) {
		return errBadSignature
	}
	return nil
}

// ParseWebhook turns one Business Rule payload into a RemoteStatus; the host drops it when no
// link matches, so ServiceNow can never create McHarbor state.
func (c *Client) ParseWebhook(_ context.Context, raw map[string]string, _ http.Header, body []byte) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	var p struct {
		SysID         string `json:"sys_id"`
		Number        string `json:"number"`
		State         string `json:"state"`
		CorrelationID string `json:"correlation_id"`
		AssignedTo    string `json:"assigned_to"`
		CloseNotes    string `json:"close_notes"`
		UpdatedOn     string `json:"sys_updated_on"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, operatorf("webhook payload is not JSON")
	}
	if !safeID.MatchString(p.SysID) {
		return nil, operatorf("webhook payload has no valid sys_id")
	}
	return []incident.RemoteStatus{{
		Ref:      c.ref(cfg, snIncident{SysID: p.SysID, Number: p.Number}),
		DedupKey: p.CorrelationID, State: mapState(p.State), Assignee: strings.TrimSpace(p.AssignedTo),
		Note: sanitize(p.CloseNotes), UpdatedAt: c.updatedAt(p.UpdatedOn),
	}}, nil
}

// updatedAt parses sys_updated_on, which the instance renders in the integration user's time zone;
// the setup guide asks for GMT, and a value that does not parse falls back to now.
func (c *Client) updatedAt(v string) time.Time {
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(v), time.UTC); err == nil {
		return t
	}
	return c.now().UTC()
}
