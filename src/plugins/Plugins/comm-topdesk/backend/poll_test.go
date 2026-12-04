// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestPollMapsAndReportsDeleted(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tas/api/incidents/id/gone" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(t, w, http.StatusOK, tdIncident{ID: "u-1", Closed: true})
	}, nil)
	got, err := cl.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "u-1"}, {ExternalID: "gone"}})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v err=%v", got, err)
	}
	for _, st := range got {
		switch st.Ref.ExternalID {
		case "gone":
			if st.State != incident.RemoteCancelled {
				t.Errorf("deleted ticket must report cancelled, got %s", st.State)
			}
		case "u-1":
			if st.State != incident.RemoteClosed {
				t.Errorf("u-1 = %s", st.State)
			}
		}
	}
}

func TestPollKeepsPartialResultsOnOneFailure(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tas/api/incidents/id/boom" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		writeJSON(t, w, http.StatusOK, tdIncident{ID: "u-1"})
	}, nil)
	got, err := cl.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "u-1"}, {ExternalID: "boom"}})
	if err != nil || len(got) != 1 {
		t.Fatalf("one bad ticket must not drop the batch: %+v err=%v", got, err)
	}
	if _, err := cl.Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "boom"}}); err == nil {
		t.Fatal("when every read fails the error must surface")
	}
}

func TestPollBoundsConcurrency(t *testing.T) {
	var cur, peak int32
	gate := make(chan struct{})
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := addInt32(&cur, 1)
		for {
			p := loadInt32(&peak)
			if n <= p || casInt32(&peak, p, n) {
				break
			}
		}
		<-gate
		addInt32(&cur, -1)
		writeJSON(t, w, http.StatusOK, tdIncident{ID: "u"})
	}, nil)
	refs := make([]incident.Ref, 12)
	for i := range refs {
		refs[i] = incident.Ref{ExternalID: "u"}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := cl.Poll(context.Background(), cfg, refs); err != nil {
			t.Error(err)
		}
	}()
	for i := 0; i < len(refs); i++ {
		gate <- struct{}{}
	}
	<-done
	if loadInt32(&peak) > pollConcurrency {
		t.Fatalf("peak concurrency %d > %d", peak, pollConcurrency)
	}
}
