// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func basicHeader(user, pass string) http.Header {
	r, _ := http.NewRequest(http.MethodPost, "https://x", nil)
	r.SetBasicAuth(user, pass)
	return r.Header
}

func TestVerifyWebhookBasic(t *testing.T) {
	c := NewClient(nil)
	cfg := map[string]string{"_webhook_secret": "s3cret"}
	if err := c.VerifyWebhook(cfg, basicHeader("mcharbor", "s3cret"), nil); err != nil {
		t.Fatalf("valid credentials rejected: %v", err)
	}
	bad := []http.Header{basicHeader("mcharbor", "wrong"), basicHeader("other", "s3cret"), {}, {"Authorization": {"Bearer s3cret"}}}
	for i, h := range bad {
		if err := c.VerifyWebhook(cfg, h, nil); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if err := c.VerifyWebhook(map[string]string{}, basicHeader("mcharbor", ""), nil); err == nil {
		t.Error("an empty secret must fail closed")
	}
}

func webhookCfg() map[string]string {
	return map[string]string{"instance_url": "https://acme.freshservice.com", "api_key": "k", "requester_email": "a@b.test", "_webhook_secret": "s"}
}

func TestParseWebhookStatusNameAndID(t *testing.T) {
	c := NewClient(nil)
	got, err := c.ParseWebhook(context.Background(), webhookCfg(), nil, []byte(`{"ticket_id":"731","status":"Pending","agent":"Ann","tags":"mcharbor"}`))
	if err != nil || len(got) != 1 || got[0].State != incident.RemoteAcknowledged || got[0].Ref.ExternalID != "731" || got[0].Assignee != "Ann" {
		t.Fatalf("got %+v err %v", got, err)
	}
	if got[0].Ref.URL != "https://acme.freshservice.com/a/tickets/731" {
		t.Fatalf("url %s", got[0].Ref.URL)
	}
	got, err = c.ParseWebhook(context.Background(), webhookCfg(), nil, []byte(`{"ticket_id":"731","status":"5"}`))
	if err != nil || got[0].State != incident.RemoteClosed {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestParseWebhookRejectsNonNumericID(t *testing.T) {
	c := NewClient(nil)
	if _, err := c.ParseWebhook(context.Background(), webhookCfg(), nil, []byte(`{"ticket_id":"../x","status":"Open"}`)); err == nil {
		t.Fatal("want error")
	}
	if _, err := c.ParseWebhook(context.Background(), webhookCfg(), nil, []byte(`{"ticket_id":"7","status":"banana"}`)); err == nil {
		t.Fatal("want error for unknown status")
	}
}

func TestParseWebhookIgnoresForeignTickets(t *testing.T) {
	c := NewClient(nil)
	got, err := c.ParseWebhook(context.Background(), webhookCfg(), nil, []byte(`{"ticket_id":"7","status":"Open","tags":"vip,printer"}`))
	if err != nil || len(got) != 0 {
		t.Fatalf("a ticket without the mcharbor tag must be ignored: %+v %v", got, err)
	}
}

func TestParseWebhookUsesCustomStatusSets(t *testing.T) {
	cfg := webhookCfg()
	cfg["cancel_status_ids"] = "9"
	got, err := NewClient(nil).ParseWebhook(context.Background(), cfg, nil, []byte(`{"ticket_id":"7","status":"9"}`))
	if err != nil || got[0].State != incident.RemoteCancelled {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestPollMapsStatusAndAssignee(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/tickets/1":
			write(t, w, `{"ticket":{"id":1,"status":3,"responder_id":55,"updated_at":"2026-12-04T10:00:00Z"}}`)
		case "/api/v2/agents/55":
			write(t, w, `{"agent":{"id":55,"first_name":"Ann","last_name":"Lee"}}`)
		case "/api/v2/tickets/2":
			w.WriteHeader(http.StatusNotFound)
		}
	}, nil)
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "1"}, {ExternalID: "2"}})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v err %v", got, err)
	}
	byID := map[string]incident.RemoteStatus{}
	for _, s := range got {
		byID[s.Ref.ExternalID] = s
	}
	if byID["1"].State != incident.RemoteAcknowledged || byID["1"].Assignee != "Ann Lee" {
		t.Fatalf("ticket 1: %+v", byID["1"])
	}
	if byID["2"].State != incident.RemoteCancelled || !strings.Contains(byID["2"].Note, "deleted in Freshservice") {
		t.Fatalf("ticket 2: %+v", byID["2"])
	}
}

func TestPollStopsOnLowBudget(t *testing.T) {
	var gets atomic.Int32
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		w.Header().Set("X-RateLimit-Remaining", "5")
		write(t, w, `{"ticket":{"id":1,"status":2}}`)
	}, nil)
	refs := make([]incident.Ref, 10)
	for i := range refs {
		refs[i] = incident.Ref{ExternalID: "1"}
	}
	got, err := c.Poll(context.Background(), cfg, refs)
	if err != nil || gets.Load() >= 10 || len(got) == 0 {
		t.Fatalf("gets=%d got=%d err=%v", gets.Load(), len(got), err)
	}
}

func TestPollKeepsPartialResultOnFailure(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/tickets/2" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		write(t, w, `{"ticket":{"id":1,"status":2}}`)
	}, nil)
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "1"}, {ExternalID: "2"}})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v err %v", got, err)
	}
}
