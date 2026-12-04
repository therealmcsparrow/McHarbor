// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// errBadSignature is the single error every verification failure returns, so a caller probing
// the public route learns nothing about which check failed.
var errBadSignature = errors.New("comm-jira-service-management: webhook rejected")

// VerifyWebhook accepts a Jira admin-webhook HMAC (X-Hub-Signature) or the shared-secret header
// that Automation and the Ops Webhook integration can send; both compare in constant time.
func (c *Client) VerifyWebhook(raw map[string]string, h http.Header, body []byte) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return errBadSignature
	}
	if !cfg.VerifySignature {
		return nil
	}
	if cfg.WebhookSecret == "" {
		return errBadSignature
	}
	if sig := h.Get("X-Hub-Signature"); sig != "" {
		given, err := hex.DecodeString(strings.TrimPrefix(sig, "sha256="))
		if err != nil || !strings.HasPrefix(sig, "sha256=") {
			return errBadSignature
		}
		m := hmac.New(sha256.New, []byte(cfg.WebhookSecret))
		m.Write(body)
		if !hmac.Equal(given, m.Sum(nil)) {
			return errBadSignature
		}
		return nil
	}
	if tok := h.Get("X-McHarbor-Token"); tok != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(cfg.WebhookSecret)) == 1 {
		return nil
	}
	return errBadSignature
}

type opsAlert struct {
	ID           string `json:"id"`
	AlertID      string `json:"alertId"`
	Alias        string `json:"alias"`
	Status       string `json:"status"`
	Acknowledged bool   `json:"acknowledged"`
	Snoozed      bool   `json:"snoozed"`
	Owner        string `json:"owner"`
}

// ParseWebhook maps a Jira issue event or a JSM Ops alert action to RemoteStatus; issues without
// the mcharbor label are ignored so a broad webhook filter cannot leak unrelated tickets inward.
func (c *Client) ParseWebhook(_ context.Context, raw map[string]string, _ http.Header, body []byte) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, configError(err)
	}
	var p struct {
		Issue *jiraIssue `json:"issue"`
		Alert *opsAlert  `json:"alert"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("%w: webhook payload is not JSON", incident.ErrOperatorMessage)
	}
	switch {
	case p.Issue != nil:
		if !contains(p.Issue.Fields.Labels, "mcharbor") {
			return nil, nil
		}
		return []incident.RemoteStatus{issueStatus(cfg, *p.Issue, c.now())}, nil
	case p.Alert != nil:
		return []incident.RemoteStatus{alertStatus(*p.Alert, c.now())}, nil
	}
	return nil, nil
}

func issueStatus(cfg jsmConfig, i jiraIssue, now time.Time) incident.RemoteStatus {
	st := incident.RemoteOpen
	switch i.Fields.Status.StatusCategory.Key {
	case "indeterminate":
		st = incident.RemoteAcknowledged
	case "done":
		st = incident.RemoteResolved
		if i.Fields.Resolution != nil && cfg.CancelResolutions[strings.ToLower(i.Fields.Resolution.Name)] {
			st = incident.RemoteCancelled
		}
	}
	who := ""
	if i.Fields.Assignee != nil {
		who = i.Fields.Assignee.DisplayName
		if who == "" {
			who = i.Fields.Assignee.Name
		}
	}
	return incident.RemoteStatus{Ref: issueRef(cfg, i.ID, i.Key), State: st, Assignee: who, UpdatedAt: now.UTC()}
}

func alertStatus(a opsAlert, now time.Time) incident.RemoteStatus {
	id := a.AlertID
	if id == "" {
		id = a.ID
	}
	st := incident.RemoteOpen
	switch {
	case a.Status == "closed":
		st = incident.RemoteClosed
	case a.Acknowledged || a.Snoozed:
		st = incident.RemoteAcknowledged
	}
	return incident.RemoteStatus{Ref: incident.Ref{ExternalID: id, Number: a.Alias}, DedupKey: a.Alias, State: st, Assignee: a.Owner, UpdatedAt: now.UTC()}
}
