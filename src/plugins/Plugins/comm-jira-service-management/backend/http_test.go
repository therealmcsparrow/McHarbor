// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestAuthHeaderPerDeployment(t *testing.T) {
	var got string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		if _, err := w.Write([]byte(`{}`)); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	c, cfg := newTestClient(t, h, nil)
	if err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, cfgMust(t, cfg).Site+"/rest/api/2/myself", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got != "Basic Ym90QGFjbWUudGVzdDpBVEFUVC1zZWNyZXQtdG9rZW4=" {
		t.Fatalf("cloud auth = %q", got)
	}
	c, cfg = newTestClient(t, h, map[string]string{"deployment": "datacenter", "email": ""})
	if err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, cfgMust(t, cfg).Site+"/rest/api/2/myself", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got != "Bearer ATATT-secret-token" {
		t.Fatalf("dc auth = %q", got)
	}
}

func TestRetryAfter(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}), nil)
	err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, cfgMust(t, cfg).Site+"/x", nil, nil)
	var ra *incident.RetryAfterError
	if !errors.As(err, &ra) || ra.After != 30*time.Second {
		t.Fatalf("got %v", err)
	}
}

func TestAlertsRejectedOnDC(t *testing.T) {
	if _, err := parseConfig(map[string]string{"instance_url": "https://jira.acme.test", "deployment": "datacenter", "mode": "alerts", "api_token": "x"}); err == nil {
		t.Fatal("alerts mode must be Cloud-only")
	}
}

func TestParseConfigRefusesPlainHTTPAndCredentialsInURL(t *testing.T) {
	for _, u := range []string{"http://acme.atlassian.net", "https://user:pw@acme.atlassian.net", "https://acme.atlassian.net/?x=1", "ftp://acme.atlassian.net"} {
		_, err := parseConfig(map[string]string{"instance_url": u, "email": "e", "api_token": "t", "service_desk_id": "1", "request_type_id": "2", "project_key": "OPS"})
		if err == nil {
			t.Errorf("%s accepted", u)
		}
	}
}

func TestOperatorErrorsNeverCarryTheToken(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		if _, err := w.Write([]byte(`{"errorMessages":["bad ATATT-secret-token here"],"errors":{"summary":"too long"}}`)); err != nil {
			t.Errorf("write: %v", err)
		}
	}), nil)
	err := c.do(context.Background(), cfgMust(t, cfg), http.MethodPost, cfgMust(t, cfg).Site+"/x", map[string]string{"a": "b"}, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || strings.Contains(err.Error(), "ATATT-secret-token") || !strings.Contains(err.Error(), "summary: too long") {
		t.Fatalf("got %v", err)
	}
}

func TestStatusClassification(t *testing.T) {
	cases := map[int]error{
		http.StatusUnauthorized: incident.ErrOperatorMessage, http.StatusForbidden: incident.ErrOperatorMessage,
		http.StatusNotFound: incident.ErrNotFound, http.StatusBadGateway: incident.ErrRetryable,
	}
	for code, want := range cases {
		c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }), nil)
		err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, cfgMust(t, cfg).Site+"/x", nil, nil)
		if !errors.Is(err, want) {
			t.Errorf("status %d: got %v, want %v", code, err, want)
		}
	}
}

func TestRedirectIsRefused(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/", http.StatusFound)
	}), nil)
	c.hc.CheckRedirect = refuseRedirect
	err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, cfgMust(t, cfg).Site+"/x", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) {
		t.Fatalf("got %v", err)
	}
}
