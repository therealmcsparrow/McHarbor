// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestAlertsOpenUsesAlias(t *testing.T) {
	var body map[string]any
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/jsm/ops/api/cid/v1/alerts":
			if err := json.Unmarshal([]byte(readBody(t, r)), &body); err != nil {
				t.Errorf("decode: %v", err)
			}
			reply(t, w, `{"requestId":"r1","result":"Request will be processed"}`)
		case r.URL.Path == "/jsm/ops/api/cid/v1/alerts/requests/r1":
			reply(t, w, `{"data":{"success":true,"alertId":"al-9"}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	ref, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if err != nil {
		t.Fatal(err)
	}
	if body["alias"] != hashKey("a:e:s", 250) || body["priority"] != "P1" || body["source"] != "McHarbor" {
		t.Fatalf("body = %v", body)
	}
	if ref.ExternalID != "al-9" {
		t.Fatalf("ref = %+v", ref)
	}
}

func TestAlertsOpenKeepsAliasRefWhileProcessing(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			reply(t, w, `{"requestId":"r1"}`)
			return
		}
		reply(t, w, `{"data":{"success":false}}`)
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	ref, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if err != nil || ref.ExternalID != "alias:a:e:s" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
}

func TestAlertsResolveLooksUpByAlias(t *testing.T) {
	var calls []string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.RequestURI())
		if r.URL.Path == "/jsm/ops/api/cid/v1/alerts/alias" {
			reply(t, w, `{"data":{"id":"al-9"}}`)
			return
		}
		reply(t, w, `{"requestId":"r2"}`)
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	if err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "alias:xyz"}, fire("xyz")); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(calls, "|")
	if !strings.Contains(joined, "POST /jsm/ops/api/cid/v1/alerts/al-9/close") || strings.Contains(joined, "alerts//") {
		t.Fatalf("calls = %s", joined)
	}
}

func TestAlertsResolveRefusesUnprocessedAlias(t *testing.T) {
	var closed bool
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/close") {
			closed = true
		}
		reply(t, w, `{"data":{}}`)
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "alias:xyz"}, fire("xyz"))
	if err == nil || closed {
		t.Fatalf("err=%v closed=%v", err, closed)
	}
}

func TestAlertsNeedCloudID(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), map[string]string{"mode": "alerts"})
	if _, err := c.Open(context.Background(), cfg, fire("k")); err == nil {
		t.Fatal("alerts mode without cloud_id must refuse")
	}
}

func TestAlertsUpdateAddsNote(t *testing.T) {
	var path string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		reply(t, w, `{"requestId":"r3"}`)
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	if err := c.Update(context.Background(), cfg, incident.Ref{ExternalID: "al-9"}, fire("k")); err != nil || path != "/jsm/ops/api/cid/v1/alerts/al-9/notes" {
		t.Fatalf("err=%v path=%s", err, path)
	}
}

func TestAlertsResolveNeverClosesAnEmptyID(t *testing.T) {
	called := false
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	if err := c.Resolve(context.Background(), cfg, incident.Ref{}, fire("k")); err == nil || called {
		t.Fatalf("err=%v called=%v", err, called)
	}
}
