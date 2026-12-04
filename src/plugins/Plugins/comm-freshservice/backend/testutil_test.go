// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestClient(t *testing.T, h http.HandlerFunc, extra map[string]string) (*Client, map[string]string) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	cfg := map[string]string{
		"instance_url": srv.URL, "api_key": "fs-key-123456", "requester_email": "mcharbor@acme.test",
		"default_assignment_group": "42", "source_id": "2", "correlation_mode": "tag",
	}
	for k, v := range extra {
		cfg[k] = v
	}
	return NewClient(srv.Client()), cfg
}

func cfgMust(t *testing.T, raw map[string]string) fsConfig {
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
