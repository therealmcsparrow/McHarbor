// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestRemoteStateMapping(t *testing.T) {
	cases := []struct {
		name string
		inc  tdIncident
		want incident.RemoteState
		who  string
	}{
		{"group only", tdIncident{Operator: &tdOperator{Name: "NOC", Status: "operatorGroup"}}, incident.RemoteOpen, ""},
		{"nobody", tdIncident{}, incident.RemoteOpen, ""},
		{"person", tdIncident{Operator: &tdOperator{Name: "Jan", Status: "operator"}}, incident.RemoteAcknowledged, "Jan"},
		{"ack status", tdIncident{ProcessingStatus: &tdName{Name: "in behandeling"}}, incident.RemoteAcknowledged, ""},
		{"completed", tdIncident{Completed: true}, incident.RemoteResolved, ""},
		{"closed", tdIncident{Completed: true, Closed: true}, incident.RemoteClosed, ""},
		{"archived", tdIncident{Closed: true, ArchivingReason: &tdName{Name: "Duplicate"}}, incident.RemoteCancelled, ""},
		{"archived by id", tdIncident{ArchivingReason: &tdName{ID: "x"}}, incident.RemoteCancelled, ""},
	}
	for _, c := range cases {
		if got, who := remoteState(c.inc, "In behandeling"); got != c.want || who != c.who {
			t.Errorf("%s: %s/%q, want %s/%q", c.name, got, who, c.want, c.who)
		}
	}
}

func TestExternalNumberIsExactlySixtyAndStable(t *testing.T) {
	a, b := ExternalNumber("a1:e1:c1"), ExternalNumber("a1:e1:c2")
	if len(a) != 60 || a == b || a != ExternalNumber("a1:e1:c1") {
		t.Fatalf("a=%s b=%s", a, b)
	}
	if long := ExternalNumber(string(make([]byte, 255))); len(long) != 60 {
		t.Fatalf("long key gives %d chars", len(long))
	}
}

func TestVerifyWebhook(t *testing.T) {
	c := NewClient(http.DefaultClient)
	cfg := map[string]string{"_webhook_secret": "s3cret"}
	if err := c.VerifyWebhook(cfg, http.Header{"X-Mcharbor-Secret": {"s3cret"}}, nil); err != nil {
		t.Fatalf("valid secret rejected: %v", err)
	}
	for _, h := range []http.Header{{}, {"X-Mcharbor-Secret": {"s3cre"}}, {"X-Mcharbor-Secret": {"S3CRET"}}, {"X-Mcharbor-Secret": {"s3cret2"}}} {
		if c.VerifyWebhook(cfg, h, nil) == nil {
			t.Errorf("header %v accepted", h)
		}
	}
	if c.VerifyWebhook(map[string]string{}, http.Header{"X-Mcharbor-Secret": {""}}, nil) == nil {
		t.Error("a channel without a secret must reject everything")
	}
}

func TestParseWebhookFetchesBack(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tas/api/incidents/number/I 2609 001" {
			t.Errorf("path %q", r.URL.Path)
		}
		writeJSON(t, w, http.StatusOK, tdIncident{ID: "u-1", Number: "I 2609 001", Completed: true, ModificationDate: "2026-12-04T10:00:00Z"})
	}, nil)
	body := []byte(`{"number":"I 2609 001","closed":true,"state":"closed"}`)
	got, err := cl.ParseWebhook(context.Background(), cfg, http.Header{}, body)
	if err != nil || len(got) != 1 || got[0].Ref.ExternalID != "u-1" || got[0].State != incident.RemoteResolved {
		t.Fatalf("body claims must be ignored; got %+v err=%v", got, err)
	}
	if got[0].UpdatedAt.Year() != 2026 {
		t.Errorf("UpdatedAt = %v", got[0].UpdatedAt)
	}
	for _, bad := range []string{`{"number":"../../x"}`, `{"number":""}`, `not json`, `{"number":"I 1/2"}`} {
		if _, err := cl.ParseWebhook(context.Background(), cfg, http.Header{}, []byte(bad)); err == nil {
			t.Errorf("%s must be rejected", bad)
		}
	}
}

func TestParseWebhookUnknownNumberIsDropped(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) }, nil)
	got, err := cl.ParseWebhook(context.Background(), cfg, http.Header{}, []byte(`{"number":"I 1"}`))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v err=%v", got, err)
	}
}
