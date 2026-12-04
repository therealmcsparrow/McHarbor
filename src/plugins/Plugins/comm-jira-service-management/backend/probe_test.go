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

func requestProbeServer(t *testing.T, fields string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/2/myself":
			reply(t, w, `{"accountId":"a1"}`)
		case "/rest/servicedeskapi/servicedesk/3":
			reply(t, w, `{"id":"3","projectKey":"OPS"}`)
		case "/rest/servicedeskapi/servicedesk/3/requesttype/17/field":
			reply(t, w, fields)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
}

func TestTestPriorityNotOnForm(t *testing.T) {
	c, cfg := newTestClient(t, requestProbeServer(t, `{"requestTypeFields":[{"fieldId":"summary"},{"fieldId":"description"}]}`), nil)
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "priority") {
		t.Fatalf("got %v", err)
	}
}

func TestTestPassesWhenPriorityOnForm(t *testing.T) {
	c, cfg := newTestClient(t, requestProbeServer(t, `{"requestTypeFields":[{"fieldId":"summary"},{"fieldId":"priority"}]}`), nil)
	if err := c.Test(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestTestSkipsPriorityCheckWhenNotSent(t *testing.T) {
	c, cfg := newTestClient(t, requestProbeServer(t, `{"requestTypeFields":[{"fieldId":"summary"}]}`), map[string]string{"send_priority": "false"})
	if err := c.Test(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestTestWarnsOnReopenWindowInRequestMode(t *testing.T) {
	c, cfg := newTestClient(t, requestProbeServer(t, `{"requestTypeFields":[{"fieldId":"priority"}]}`), map[string]string{"reopen_window_minutes": "30"})
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "reopen") {
		t.Fatalf("got %v", err)
	}
}

func TestTestDetectsCloudID(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_edge/tenant_info" {
			t.Errorf("unexpected %s", r.URL.Path)
		}
		reply(t, w, `{"cloudId":"abc-123"}`)
	}), map[string]string{"mode": "alerts"})
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "abc-123") {
		t.Fatalf("got %v", err)
	}
}

func TestTestAlertsReadsAlertList(t *testing.T) {
	var got string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RequestURI()
		reply(t, w, `{"data":[]}`)
	}), map[string]string{"mode": "alerts", "cloud_id": "cid"})
	if err := c.Test(context.Background(), cfg); err != nil || got != "/jsm/ops/api/cid/v1/alerts?size=1" {
		t.Fatalf("err=%v got=%s", err, got)
	}
}

func TestSendOpensADeduplicatedPlainRequest(t *testing.T) {
	var created int
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/2/search/jql":
			reply(t, w, `{"issues":[]}`)
		case "/rest/servicedeskapi/request":
			created++
			reply(t, w, `{"issueId":"1","issueKey":"OPS-1"}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}), nil)
	if err := c.Send(context.Background(), cfg, plugin.NotificationMessage{Title: "Hello", Message: "m", Level: "error"}); err != nil || created != 1 {
		t.Fatalf("err=%v created=%d", err, created)
	}
}
