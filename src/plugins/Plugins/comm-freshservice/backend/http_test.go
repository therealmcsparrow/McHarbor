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

func TestBasicAuthWithX(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "fs-key-123456" || p != "X" {
			t.Errorf("basic auth = %q/%q/%v", u, p, ok)
		}
		write(t, w, `{"tickets":[]}`)
	}, nil)
	if err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/v2/tickets?per_page=1", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRetryAfter(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "42")
		w.WriteHeader(http.StatusTooManyRequests)
	}, nil)
	err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/v2/tickets", nil, nil)
	var ra *incident.RetryAfterError
	if !errors.As(err, &ra) || ra.After != 42*time.Second {
		t.Fatalf("got %v", err)
	}
}

func TestValidationErrorListsFields(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		write(t, w, `{"description":"Validation failed","errors":[{"field":"custom_fields.resolution_code","message":"It should not be blank as this is a mandatory field","code":"missing_field"}]}`)
	}, nil)
	err := c.do(context.Background(), cfgMust(t, cfg), http.MethodPut, "/api/v2/tickets/9", map[string]int{"status": 4}, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "custom_fields.resolution_code") {
		t.Fatalf("got %v", err)
	}
}

func TestStatusClassification(t *testing.T) {
	cases := []struct {
		code int
		want error
	}{
		{http.StatusUnauthorized, incident.ErrOperatorMessage},
		{http.StatusForbidden, incident.ErrOperatorMessage},
		{http.StatusNotFound, incident.ErrNotFound},
		{http.StatusBadGateway, incident.ErrRetryable},
	}
	for _, tc := range cases {
		c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.code) }, nil)
		err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/v2/tickets/1", nil, nil)
		if !errors.Is(err, tc.want) {
			t.Errorf("%d: got %v, want %v", tc.code, err, tc.want)
		}
	}
}

func TestAPIKeyNeverInOperatorText(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		write(t, w, `{"description":"bad key fs-key-123456 supplied"}`)
	}, nil)
	err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/v2/tickets", nil, nil)
	if err == nil || strings.Contains(err.Error(), "fs-key-123456") {
		t.Fatalf("api key leaked: %v", err)
	}
}

func TestRateBudgetHeaderRead(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "7")
		write(t, w, `{}`)
	}, nil)
	rem := -2
	if err := c.doRate(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/v2/tickets", nil, nil, &rem); err != nil || rem != 7 {
		t.Fatalf("rem=%d err=%v", rem, err)
	}
}

func TestRedirectRefused(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.invalid/", http.StatusFound)
	}, nil)
	c.hc.CheckRedirect = func(*http.Request, []*http.Request) error { return errRedirect }
	err := c.do(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/v2/tickets", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) {
		t.Fatalf("got %v", err)
	}
}
