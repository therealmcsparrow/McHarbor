// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestDefaultClientRefusesRedirect(t *testing.T) {
	hits := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "https://elsewhere.invalid/steal", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	c := NewClient(nil)
	c.hc.Transport = srv.Client().Transport
	cfg := cfgMust(t, map[string]string{
		"instance_url": srv.URL, "mode": "incident", "auth_type": "basic",
		"username": "mch", "password": "s3cret-pw", "caller_id": "mch.integration",
		"close_code": "Solution provided", "event_source": "McHarbor",
	})
	err := c.doJSON(context.Background(), cfg, http.MethodGet, "/api/now/table/incident", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || errors.Is(err, incident.ErrRetryable) || hits != 1 {
		t.Fatalf("the default client must refuse the redirect as a permanent operator error: err=%v hits=%d", err, hits)
	}
}
