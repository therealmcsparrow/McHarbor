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

func TestPollRequestsUsesKeyIn(t *testing.T) {
	var searches int32
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&searches, 1)
		jql := r.URL.Query().Get("jql")
		if jql != `key in ("OPS-1","OPS-2","OPS-3")` {
			t.Errorf("jql = %s", jql)
		}
		reply(t, w, `{"issues":[
			{"id":"1","key":"OPS-1","fields":{"labels":[],"status":{"statusCategory":{"key":"new"}}}},
			{"id":"2","key":"OPS-2","fields":{"labels":[],"status":{"statusCategory":{"key":"done"}},"resolution":{"name":"Done"}}}]}`)
	}), nil)
	refs := []incident.Ref{{Number: "OPS-1"}, {Number: "OPS-2"}, {Number: "OPS-3"}}
	got, err := c.Poll(context.Background(), cfg, refs)
	if err != nil || atomic.LoadInt32(&searches) != 1 || len(got) != 3 {
		t.Fatalf("got %+v err %v searches %d", got, err, searches)
	}
	byKey := map[string]incident.RemoteStatus{}
	for _, s := range got {
		byKey[s.Ref.Number] = s
	}
	if byKey["OPS-1"].State != incident.RemoteOpen || byKey["OPS-2"].State != incident.RemoteResolved {
		t.Fatalf("states = %+v", byKey)
	}
	if s := byKey["OPS-3"]; s.State != incident.RemoteCancelled || s.Note != "not found in Jira" {
		t.Fatalf("missing key = %+v", s)
	}
}

func TestPollRejectsMalformedKeys(t *testing.T) {
	called := false
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		reply(t, w, `{"issues":[]}`)
	}), nil)
	_, _ = c.Poll(context.Background(), cfg, []incident.Ref{{Number: `OPS-1") OR project = "X`}})
	if called {
		t.Fatal("a malformed key must never reach JQL")
	}
}

func TestPollAlertsResolvesAliasRefs(t *testing.T) {
	var calls []string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		switch r.URL.Path {
		case "/jsm/ops/api/cid/v1/alerts/alias":
			reply(t, w, `{"data":{"id":"al-9"}}`)
		case "/jsm/ops/api/cid/v1/alerts/al-9":
			reply(t, w, `{"data":{"id":"al-9","alias":"xyz","status":"open","acknowledged":true}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "alias:xyz"}})
	if err != nil || len(got) != 1 || got[0].State != incident.RemoteAcknowledged || got[0].Ref.ExternalID != "al-9" {
		t.Fatalf("got %+v err %v", got, err)
	}
	if !strings.Contains(strings.Join(calls, ","), "/alerts/al-9") {
		t.Fatalf("calls = %v", calls)
	}
}

func TestPollAlertsKeepsPartialResults(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/al-2") {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		reply(t, w, `{"data":{"id":"al-1","alias":"a","status":"closed"}}`)
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "al-1"}, {ExternalID: "al-2"}})
	if len(got) != 1 || got[0].State != incident.RemoteClosed {
		t.Fatalf("got %+v err %v", got, err)
	}
}
