// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func newTestClient(t *testing.T, h http.Handler, extra map[string]string) (*Client, map[string]string) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	t.Cleanup(tokens.reset)
	hc := srv.Client()
	hc.CheckRedirect = refuseRedirect
	cfg := map[string]string{
		"instance_url": srv.URL, "mode": "incident", "auth_type": "basic",
		"username": "mch", "password": "s3cret-pw", "caller_id": "mch.integration",
		"close_code": "Solution provided", "event_source": "McHarbor",
	}
	for k, v := range extra {
		cfg[k] = v
	}
	c := NewClient(hc)
	c.now = func() time.Time { return time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC) }
	return c, cfg
}

func cfgMust(t *testing.T, raw map[string]string) snConfig {
	t.Helper()
	c, err := parseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func write(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Error(err)
	}
}

func fire(key string) incident.Event {
	return incident.Event{DedupKey: key, State: incident.StateFiring, Severity: incident.SeverityCritical,
		Title: "CPU high on web", Message: "cpu 97%", EnvironmentName: "prod", SubjectName: "web", Link: "https://mch/alerts"}
}
