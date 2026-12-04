// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

const testToken = "tok-SECRET-123"

func newTestClient(t *testing.T, h http.HandlerFunc, extra map[string]string) (*Client, map[string]string) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	cfg := map[string]string{
		"instance_url": srv.URL, "login_name": "mcharbor-api", "application_token": testToken, "caller_name": "McHarbor",
	}
	for k, v := range extra {
		cfg[k] = v
	}
	return NewClient(srv.Client()), cfg
}

func write(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Error(err)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

func readJSON(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Errorf("decode body: %v", err)
	}
	return m
}

func addInt32(p *int32, d int32) int32   { return atomic.AddInt32(p, d) }
func loadInt32(p *int32) int32           { return atomic.LoadInt32(p) }
func casInt32(p *int32, o, n int32) bool { return atomic.CompareAndSwapInt32(p, o, n) }
