// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const listQuery = "?type=Incident&system=McHarbor&time=0&skip=0&size=1&layout=Id"

func mustCfg(t *testing.T, raw map[string]string) smConfig {
	t.Helper()
	c, err := parseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestExpiredTokenReloginsOnce(t *testing.T) {
	f, srv, raw := newFakeSMAX(t)
	cfg := mustCfg(t, raw)
	c := testClient(srv)
	var out cesGetResponse
	if err := c.call(context.Background(), cfg, "GET", listQuery, nil, &out); err != nil {
		t.Fatalf("first call: %v", err)
	}
	f.expireOne = true
	if err := c.call(context.Background(), cfg, "GET", listQuery, nil, &out); err != nil {
		t.Fatalf("call after expiry must relogin and succeed: %v", err)
	}
	if f.logins != 2 {
		t.Fatalf("logins = %d, want 2", f.logins)
	}
}

func TestHTMLLoginPageIsNeverDecoded(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/authenticate/") {
			write(t, w, "tok")
			return
		}
		w.Header().Set("Content-Type", "text/html")
		write(t, w, "<html>sign in</html>")
	}))
	defer srv.Close()
	raw := map[string]string{"instance_url": srv.URL, "tenant_id": "1", "username": "u", "password": "p", "external_system": "s", "service_id": "1", "completion_code": "x"}
	err := NewClient(srv.Client()).call(context.Background(), mustCfg(t, raw), "GET", listQuery, nil, &cesGetResponse{})
	if err == nil || !isOperator(err) || strings.Contains(err.Error(), "decode") {
		t.Fatalf("want operator error after the second rejection, got %v", err)
	}
}

func TestBadPasswordIsOperatorMessage(t *testing.T) {
	_, srv, raw := newFakeSMAX(t)
	raw["password"] = "wrong"
	err := testClient(srv).call(context.Background(), mustCfg(t, raw), "GET", listQuery, nil, nil)
	if err == nil || !isOperator(err) || containsSecret(err.Error(), "wrong") {
		t.Fatalf("want sanitised operator error, got %v", err)
	}
}

func TestServerErrorIsRetryable(t *testing.T) {
	f, srv, raw := newFakeSMAX(t)
	f.getStatus = 503
	err := testClient(srv).call(context.Background(), mustCfg(t, raw), "GET", "/1?type=Incident", nil, nil)
	if !errors.Is(err, incident.ErrRetryable) {
		t.Fatalf("got %v", err)
	}
}

func TestRedirectIsRefused(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.invalid/", http.StatusFound)
	}))
	defer srv.Close()
	hc := srv.Client()
	hc.CheckRedirect = noRedirect
	raw := map[string]string{"instance_url": srv.URL, "tenant_id": "1", "username": "u", "password": "p", "external_system": "s", "service_id": "1", "completion_code": "x"}
	err := NewClient(hc).Test(context.Background(), raw)
	if err == nil || !isOperator(err) || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("got %v", err)
	}
}
