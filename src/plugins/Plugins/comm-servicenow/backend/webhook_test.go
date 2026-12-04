// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func sign(secret, ts string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func TestVerifyWebhook(t *testing.T) {
	c := NewClient(nil)
	cfg := with(map[string]string{"_webhook_secret": "whsec"})
	body := []byte(`{"sys_id":"abc","state":"2"}`)
	now := strconv.FormatInt(time.Now().Unix(), 10)
	old := strconv.FormatInt(time.Now().Add(-6*time.Minute).Unix(), 10)
	future := strconv.FormatInt(time.Now().Add(6*time.Minute).Unix(), 10)
	cases := []struct {
		name string
		ts   string
		sig  string
		body []byte
		ok   bool
	}{
		{"valid", now, sign("whsec", now, body), body, true},
		{"wrong secret", now, sign("nope", now, body), body, false},
		{"tampered body", now, sign("whsec", now, body), []byte(`{"sys_id":"abc","state":"6"}`), false},
		{"replayed", old, sign("whsec", old, body), body, false},
		{"future", future, sign("whsec", future, body), body, false},
		{"missing ts", "", sign("whsec", "", body), body, false},
		{"garbage sig", now, "!!!", body, false},
		{"missing sig", now, "", body, false},
	}
	for _, tc := range cases {
		h := http.Header{}
		if tc.ts != "" {
			h.Set("X-McHarbor-Timestamp", tc.ts)
		}
		if tc.sig != "" {
			h.Set("X-McHarbor-Signature", tc.sig)
		}
		if err := c.VerifyWebhook(cfg, h, tc.body); (err == nil) != tc.ok {
			t.Errorf("%s: err=%v", tc.name, err)
		}
	}
}

func TestVerifyWebhookWithoutSecretFailsClosed(t *testing.T) {
	c := NewClient(nil)
	body := []byte(`{}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	h := http.Header{}
	h.Set("X-McHarbor-Timestamp", ts)
	h.Set("X-McHarbor-Signature", sign("", ts, body))
	if err := c.VerifyWebhook(base(), h, body); err == nil {
		t.Fatal("an empty webhook secret must never verify")
	}
}

func TestVerifyWebhookSignatureOptOut(t *testing.T) {
	c := NewClient(nil)
	if err := c.VerifyWebhook(with(map[string]string{"verify_signature": "false"}), http.Header{}, []byte(`{}`)); err != nil {
		t.Fatalf("verify_signature=false leaves the host URL token as the only check: %v", err)
	}
}

func TestParseWebhookMapsState(t *testing.T) {
	c := NewClient(nil)
	c.now = func() time.Time { return time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC) }
	cases := []struct {
		state string
		want  incident.RemoteState
	}{
		{"1", incident.RemoteOpen}, {"2", incident.RemoteAcknowledged}, {"3", incident.RemoteAcknowledged},
		{"6", incident.RemoteResolved}, {"7", incident.RemoteClosed}, {"8", incident.RemoteCancelled}, {"42", incident.RemoteOpen},
	}
	for _, tc := range cases {
		got, err := c.ParseWebhook(context.Background(), base(), nil,
			[]byte(`{"sys_id":"abc","number":"INC1","state":"`+tc.state+`","correlation_id":"a:e:s","assigned_to":"jdoe","close_notes":"fixed","sys_updated_on":"2026-09-25 10:00:00"}`))
		if err != nil || len(got) != 1 {
			t.Fatalf("state %s: got %v err %v", tc.state, got, err)
		}
		if got[0].State != tc.want || got[0].Ref.ExternalID != "abc" || got[0].Ref.Number != "INC1" || got[0].Assignee != "jdoe" ||
			got[0].DedupKey != "a:e:s" || got[0].Note != "fixed" || got[0].UpdatedAt.Year() != 2026 || got[0].UpdatedAt.Month() != 9 {
			t.Fatalf("state %s: status = %+v", tc.state, got[0])
		}
	}
}

func TestParseWebhookRejectsBadPayloads(t *testing.T) {
	c := NewClient(nil)
	for _, body := range []string{`not json`, `{}`, `{"sys_id":"a/b"}`, `{"sys_id":"../x"}`} {
		if got, err := c.ParseWebhook(context.Background(), base(), nil, []byte(body)); err == nil {
			t.Errorf("%s must be refused, got %v", body, got)
		}
	}
}

func TestParseWebhookBadTimestampFallsBackToNow(t *testing.T) {
	c := NewClient(nil)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	got, err := c.ParseWebhook(context.Background(), base(), nil, []byte(`{"sys_id":"abc","state":"2","sys_updated_on":"yesterday"}`))
	if err != nil || !got[0].UpdatedAt.Equal(now) {
		t.Fatalf("got %v err %v", got, err)
	}
}
