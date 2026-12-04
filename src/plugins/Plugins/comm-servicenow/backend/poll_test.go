// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestPollBatchesSysIDs(t *testing.T) {
	var gets atomic.Int32
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		if r.URL.Path != "/api/now/table/incident" {
			t.Errorf("path %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("sysparm_query") != "sys_idINa,b,c" || q.Get("sysparm_exclude_reference_link") != "true" || q.Get("sysparm_limit") != "50" {
			t.Errorf("query = %v", q)
		}
		write(t, w, `{"result":[
			{"sys_id":"a","number":"INC1","state":"1","correlation_id":"k1","assigned_to.user_name":"","sys_updated_on":"2026-12-04 09:00:00"},
			{"sys_id":"b","number":"INC2","state":"6","correlation_id":"k2","assigned_to.user_name":"jdoe","sys_updated_on":"2026-12-04 09:30:00","close_notes":"done"}]}`)
	}), nil)
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "a"}, {ExternalID: "b"}, {ExternalID: "c"}})
	if err != nil {
		t.Fatal(err)
	}
	if gets.Load() != 1 {
		t.Fatalf("three refs must be one GET, got %d", gets.Load())
	}
	by := map[string]incident.RemoteStatus{}
	for _, s := range got {
		by[s.Ref.ExternalID] = s
	}
	if len(by) != 3 {
		t.Fatalf("every ref needs a status: %v", got)
	}
	if by["a"].State != incident.RemoteOpen || by["b"].State != incident.RemoteResolved || by["b"].Assignee != "jdoe" || by["b"].Note != "done" || by["b"].DedupKey != "k2" {
		t.Fatalf("statuses = %+v", by)
	}
	if by["c"].State != incident.RemoteCancelled || by["c"].Note != "deleted in ServiceNow" {
		t.Fatalf("a missing sys_id is cancelled, not an error: %+v", by["c"])
	}
}

func TestPollChunksAtFifty(t *testing.T) {
	var gets atomic.Int32
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		if n := strings.Count(r.URL.Query().Get("sysparm_query"), ",") + 1; n > 50 {
			t.Errorf("%d ids in one query", n)
		}
		write(t, w, `{"result":[]}`)
	}), nil)
	refs := make([]incident.Ref, 120)
	for i := range refs {
		refs[i] = incident.Ref{ExternalID: "id" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('a'+i/26))}
	}
	if _, err := c.Poll(context.Background(), cfg, refs); err != nil {
		t.Fatal(err)
	}
	if gets.Load() != 3 {
		t.Fatalf("120 refs = 3 chunks, got %d", gets.Load())
	}
}

func TestPollEventModeRefs(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/now/table/em_alert" {
			t.Errorf("path %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("sysparm_query"); got != "message_keyINk1,k2,k3^ORDERBYDESCsys_updated_on" {
			t.Errorf("query = %q", got)
		}
		write(t, w, `{"result":[
			{"sys_id":"e1","number":"Alert0001","state":"Open","acknowledged":"true","message_key":"k1","incident.number":"INC77","sys_updated_on":"2026-12-04 09:30:00"},
			{"sys_id":"e0","number":"Alert0000","state":"Closed","acknowledged":"false","message_key":"k1","incident.number":"","sys_updated_on":"2026-12-03 09:30:00"},
			{"sys_id":"e2","number":"Alert0002","state":"Reopen","acknowledged":"false","message_key":"k2","incident.number":"","sys_updated_on":"2026-12-04 09:00:00"}]}`)
	}), map[string]string{"mode": "event"})
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "em:k1"}, {ExternalID: "em:k2"}, {ExternalID: "em:k3"}})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]incident.RemoteStatus{}
	for _, s := range got {
		by[s.Ref.ExternalID] = s
	}
	if len(by) != 2 {
		t.Fatalf("an alert that does not exist yet is skipped, not cancelled: %v", got)
	}
	if by["em:k1"].State != incident.RemoteAcknowledged || by["em:k1"].Ref.Number != "INC77" || by["em:k1"].DedupKey != "k1" {
		t.Fatalf("newest row wins and the incident number replaces the alert number: %+v", by["em:k1"])
	}
	if by["em:k2"].State != incident.RemoteOpen || by["em:k2"].Ref.Number != "Alert0002" {
		t.Fatalf("k2 = %+v", by["em:k2"])
	}
}

func TestPollEventClosedAlert(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		write(t, w, `{"result":[{"sys_id":"e1","number":"Alert1","state":"Closed","acknowledged":"false","message_key":"k1","sys_updated_on":"2026-12-04 09:30:00"}]}`)
	}), map[string]string{"mode": "event"})
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "em:k1"}})
	if err != nil || len(got) != 1 || got[0].State != incident.RemoteClosed {
		t.Fatalf("got %v err %v", got, err)
	}
}

func TestPollSkipsMalformedRefs(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("sysparm_query"); q != "sys_idINgood" {
			t.Errorf("a malformed id reached the query: %q", q)
		}
		write(t, w, `{"result":[{"sys_id":"good","number":"INC1","state":"2"}]}`)
	}), nil)
	got, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "good"}, {ExternalID: "x^ORactive=true"}, {ExternalID: ""}})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v err %v", got, err)
	}
}

func TestPollFailureReturnsTheError(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}), nil)
	if _, err := c.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "a"}}); !errors.Is(err, incident.ErrRetryable) {
		t.Fatalf("want a retryable error, got %v", err)
	}
}
