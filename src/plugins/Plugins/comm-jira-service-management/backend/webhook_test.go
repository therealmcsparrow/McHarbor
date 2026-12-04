// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func baseRaw() map[string]string {
	return map[string]string{"instance_url": "https://acme.atlassian.net", "email": "e", "api_token": "t",
		"service_desk_id": "1", "request_type_id": "2", "project_key": "OPS", "_webhook_secret": "whsec"}
}

func TestVerifyHubSignature(t *testing.T) {
	c := NewClient(nil)
	cfg := baseRaw()
	body := []byte(`{"webhookEvent":"jira:issue_updated"}`)
	m := hmac.New(sha256.New, []byte("whsec"))
	m.Write(body)
	good := "sha256=" + hex.EncodeToString(m.Sum(nil))
	cases := map[string]struct {
		h  http.Header
		ok bool
	}{
		"hub ok":        {http.Header{"X-Hub-Signature": {good}}, true},
		"hub tampered":  {http.Header{"X-Hub-Signature": {"sha256=" + hex.EncodeToString(make([]byte, 32))}}, false},
		"hub wrong alg": {http.Header{"X-Hub-Signature": {"sha1=abcd"}}, false},
		"token ok":      {http.Header{"X-Mcharbor-Token": {"whsec"}}, true},
		"token bad":     {http.Header{"X-Mcharbor-Token": {"whsed"}}, false},
		"nothing":       {http.Header{}, false},
	}
	for name, tc := range cases {
		if err := c.VerifyWebhook(cfg, tc.h, body); (err == nil) != tc.ok {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}

func TestVerifyFailsClosedWithoutSecret(t *testing.T) {
	cfg := baseRaw()
	delete(cfg, "_webhook_secret")
	if err := NewClient(nil).VerifyWebhook(cfg, http.Header{"X-Mcharbor-Token": {""}}, nil); err == nil {
		t.Fatal("no secret must reject")
	}
}

func TestVerifySignatureOffAcceptsURLTokenAlone(t *testing.T) {
	cfg := baseRaw()
	cfg["verify_signature"] = "false"
	if err := NewClient(nil).VerifyWebhook(cfg, http.Header{}, nil); err != nil {
		t.Fatalf("err=%v", err)
	}
}

func TestParseIssueWebhookCancelledResolution(t *testing.T) {
	c := NewClient(nil)
	body := []byte(`{"webhookEvent":"jira:issue_updated","issue":{"id":"10001","key":"OPS-7","fields":{"labels":["mcharbor","mchk0011223344556677"],"status":{"statusCategory":{"key":"done"}},"resolution":{"name":"Won't Do"},"assignee":{"displayName":"Jo Doe"}}}}`)
	got, err := c.ParseWebhook(context.Background(), baseRaw(), nil, body)
	if err != nil || len(got) != 1 || got[0].State != incident.RemoteCancelled || got[0].Ref.Number != "OPS-7" || got[0].Assignee != "Jo Doe" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestParseIssueWebhookStatusCategories(t *testing.T) {
	c := NewClient(nil)
	cases := map[string]incident.RemoteState{"new": incident.RemoteOpen, "indeterminate": incident.RemoteAcknowledged, "done": incident.RemoteResolved}
	for cat, want := range cases {
		body := []byte(`{"issue":{"id":"1","key":"OPS-1","fields":{"labels":["mcharbor"],"status":{"statusCategory":{"key":"` + cat + `"}},"resolution":{"name":"Done"}}}}`)
		got, err := c.ParseWebhook(context.Background(), baseRaw(), nil, body)
		if err != nil || len(got) != 1 || got[0].State != want {
			t.Errorf("%s: got %+v err %v", cat, got, err)
		}
	}
}

func TestParseIgnoresIssuesWithoutTheMcharborLabel(t *testing.T) {
	body := []byte(`{"issue":{"id":"1","key":"OPS-1","fields":{"labels":["other"],"status":{"statusCategory":{"key":"done"}}}}}`)
	got, err := NewClient(nil).ParseWebhook(context.Background(), baseRaw(), nil, body)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestParseRejectsNonJSON(t *testing.T) {
	if _, err := NewClient(nil).ParseWebhook(context.Background(), baseRaw(), nil, []byte("nope")); err == nil {
		t.Fatal("non-JSON must error")
	}
}

func TestParseOpsAlertWebhook(t *testing.T) {
	c := NewClient(nil)
	cfg := map[string]string{"instance_url": "https://acme.atlassian.net", "email": "e", "api_token": "t", "mode": "alerts", "cloud_id": "cid"}
	body := []byte(`{"action":"Acknowledge","alert":{"alertId":"al-9","alias":"a:e:s","status":"open","acknowledged":true,"owner":"jo@acme.test"}}`)
	got, err := c.ParseWebhook(context.Background(), cfg, nil, body)
	if err != nil || len(got) != 1 || got[0].State != incident.RemoteAcknowledged || got[0].Ref.ExternalID != "al-9" || got[0].DedupKey != "a:e:s" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestAlertStatusClosedAndSnoozed(t *testing.T) {
	if s := alertStatus(opsAlert{AlertID: "1", Status: "closed"}, time.Time{}); s.State != incident.RemoteClosed {
		t.Fatal(s.State)
	}
	if s := alertStatus(opsAlert{AlertID: "1", Status: "open", Snoozed: true}, time.Time{}); s.State != incident.RemoteAcknowledged {
		t.Fatal(s.State)
	}
}
