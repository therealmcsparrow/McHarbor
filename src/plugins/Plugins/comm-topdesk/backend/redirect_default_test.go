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
	cfg, err := parseConfig(map[string]string{
		"instance_url": srv.URL, "login_name": "mcharbor-api", "application_token": testToken, "caller_name": "McHarbor",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.do(context.Background(), cfg, http.MethodGet, "/incidents", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || hits != 1 {
		t.Fatalf("the default client must refuse the redirect as an operator error: err=%v hits=%d", err, hits)
	}
}
