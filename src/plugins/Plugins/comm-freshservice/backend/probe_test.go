// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func probeServer(t *testing.T, filterCode int, fields string, posts *int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method != http.MethodGet:
			*posts++
		case r.URL.Path == "/api/v2/agents/me":
			write(t, w, `{"agent":{"id":1}}`)
		case r.URL.Path == "/api/v2/tickets/filter":
			if filterCode != 200 {
				w.WriteHeader(filterCode)
				write(t, w, `{"description":"Validation failed","errors":[{"field":"query","message":"tag is not a valid filter field"}]}`)
				return
			}
			write(t, w, `{"tickets":[],"total":0}`)
		case r.URL.Path == "/api/v2/requesters":
			write(t, w, `{"requesters":[]}`)
		case r.URL.Path == "/api/v2/ticket_form_fields":
			write(t, w, fields)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}
}

func TestTestRejectsUnsupportedTagFilter(t *testing.T) {
	posts := 0
	c, cfg := newTestClient(t, probeServer(t, http.StatusBadRequest, `{"ticket_fields":[]}`, &posts), nil)
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "custom_field") {
		t.Fatalf("err = %v", err)
	}
}

func TestTestWarnsRequiredForClosure(t *testing.T) {
	posts := 0
	c, cfg := newTestClient(t, probeServer(t, 200, `{"ticket_fields":[{"name":"resolution_code","required_for_closure":true},{"name":"note","required_for_closure":false}]}`, &posts), nil)
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "resolution_code") || strings.Contains(err.Error(), "note") {
		t.Fatalf("err = %v", err)
	}
	if posts != 0 {
		t.Fatal("Test must be read-only")
	}
}

func TestTestPassesWhenResolveFieldsCoverClosure(t *testing.T) {
	posts := 0
	c, cfg := newTestClient(t, probeServer(t, 200, `{"ticket_fields":[{"name":"resolution_code","required_for_closure":true}]}`, &posts),
		map[string]string{"resolve_fields": `{"custom_fields":{"resolution_code":"Monitoring"}}`})
	if err := c.Test(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestTestCustomFieldMustExist(t *testing.T) {
	posts := 0
	c, cfg := newTestClient(t, probeServer(t, 200, `{"ticket_fields":[{"name":"other"}]}`, &posts),
		map[string]string{"correlation_mode": "custom_field", "correlation_field": "mcharbor_key"})
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "mcharbor_key") {
		t.Fatalf("err = %v", err)
	}
}

func TestSendOpensTicketUnderARandomKey(t *testing.T) {
	var body map[string]any
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			write(t, w, `{"tickets":[]}`)
			return
		}
		body = readJSON(t, r)
		w.WriteHeader(http.StatusCreated)
		write(t, w, `{"ticket":{"id":1}}`)
	}, nil)
	msg := plugin.NotificationMessage{Title: "Backup done", Message: "ok", Level: "warning"}
	if err := c.Send(context.Background(), cfg, msg); err != nil {
		t.Fatal(err)
	}
	first := body["tags"].([]any)[1]
	if body["priority"].(float64) != 3 || !strings.HasPrefix(first.(string), "mchk") {
		t.Fatalf("body = %v", body)
	}
	if err := c.Send(context.Background(), cfg, msg); err != nil {
		t.Fatal(err)
	}
	if body["tags"].([]any)[1] == first {
		t.Fatal("two sends must not share a correlation token")
	}
}
