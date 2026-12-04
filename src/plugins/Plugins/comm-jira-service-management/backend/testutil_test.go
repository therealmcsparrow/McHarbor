// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func newTestClient(t *testing.T, h http.Handler, extra map[string]string) (*Client, map[string]string) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	cfg := map[string]string{
		"instance_url": srv.URL, "deployment": "cloud", "mode": "request",
		"email": "bot@acme.test", "api_token": "ATATT-secret-token",
		"service_desk_id": "3", "request_type_id": "17", "project_key": "OPS",
		"resolve_transition": "Resolve", "resolution_name": "Done",
	}
	for k, v := range extra {
		cfg[k] = v
	}
	c := NewClient(srv.Client())
	c.opsBase = srv.URL
	return c, cfg
}

func cfgMust(t *testing.T, raw map[string]string) jsmConfig {
	t.Helper()
	c, err := parseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func fire(key string) incident.Event {
	return incident.Event{DedupKey: key, State: incident.StateFiring, Severity: incident.SeverityCritical, Title: "Disk full", Message: "95%", EnvironmentName: "prod"}
}
