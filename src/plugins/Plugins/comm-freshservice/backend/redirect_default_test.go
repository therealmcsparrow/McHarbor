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
		"instance_url": srv.URL, "api_key": "fs-key-123456", "requester_email": "mcharbor@acme.test",
		"default_assignment_group": "42", "source_id": "2", "correlation_mode": "tag",
	})
	err := c.do(context.Background(), cfg, http.MethodGet, "/api/v2/tickets", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || hits != 1 {
		t.Fatalf("the default client must refuse the redirect as an operator error: err=%v hits=%d", err, hits)
	}
}
