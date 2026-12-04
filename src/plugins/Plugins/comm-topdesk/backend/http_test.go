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

func TestDoMapsStatuses(t *testing.T) {
	cases := []struct {
		status int
		header string
		body   string
		check  func(error) bool
	}{
		{429, "7", "", func(e error) bool {
			var ra *incident.RetryAfterError
			return errors.As(e, &ra) && ra.After == 7*time.Second
		}},
		{503, "", "", func(e error) bool { return errors.Is(e, incident.ErrRetryable) }},
		{500, "", "", func(e error) bool { return errors.Is(e, incident.ErrRetryable) }},
		{404, "", "", func(e error) bool { return errors.Is(e, incident.ErrNotFound) }},
		{401, "", "", func(e error) bool {
			return errors.Is(e, incident.ErrOperatorMessage) && !errors.Is(e, incident.ErrNotFound)
		}},
		{400, "", `[{"message":"Brief description too long; Authorization: Basic bWNoOnRvaw== tok-SECRET-123"}]`, func(e error) bool {
			return errors.Is(e, incident.ErrOperatorMessage) && strings.Contains(e.Error(), "Brief description") &&
				!strings.Contains(e.Error(), "bWNoOnRvaw") && !strings.Contains(e.Error(), testToken)
		}},
		{206, "", `[{"id":"a"}]`, func(e error) bool { return e == nil }},
		{204, "", "", func(e error) bool { return e == nil }},
	}
	for _, c := range cases {
		cl, cfgMap := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if u, p, ok := r.BasicAuth(); !ok || u != "mcharbor-api" || p != testToken {
				t.Errorf("basic auth missing")
			}
			if c.header != "" {
				w.Header().Set("Retry-After", c.header)
			}
			w.WriteHeader(c.status)
			if c.body != "" {
				write(t, w, c.body)
			}
		}, nil)
		cfg, err := parseConfig(cfgMap)
		if err != nil {
			t.Fatal(err)
		}
		var out []tdIncident
		_, err = cl.do(context.Background(), cfg, http.MethodGet, "/incidents", nil, &out)
		if !c.check(err) {
			t.Errorf("status %d: unexpected err %v", c.status, err)
		}
	}
}

func TestDoRefusesRedirect(t *testing.T) {
	var hits int
	cl, cfgMap := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "https://elsewhere.example/steal", http.StatusFound)
	}, nil)
	cl.hc.CheckRedirect = func(*http.Request, []*http.Request) error { return errRedirect }
	cfg, err := parseConfig(cfgMap)
	if err != nil {
		t.Fatal(err)
	}
	_, err = cl.do(context.Background(), cfg, http.MethodGet, "/incidents", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || hits != 1 {
		t.Fatalf("err=%v hits=%d", err, hits)
	}
}
