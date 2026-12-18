// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	vaultID = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	itemID  = "bbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// fakeSDK stands in for the 1Password SDK: it knows one reference and one token.
type fakeSDK struct {
	seen *[]string
}

func (f fakeSDK) resolve(_ context.Context, ref string) (string, error) {
	*f.seen = append(*f.seen, ref)
	switch ref {
	case "op://Prod/Postgres/password":
		return "pg-pass", nil
	case "op://Prod/Postgres/admin/username":
		return "root", nil
	}
	return "", errors.New("error resolving secret reference: no item matched the secret reference query")
}

func (f fakeSDK) listVaults(context.Context) error { return nil }

func sdkWith(seen *[]string) sdkFactory {
	return func(_ context.Context, token string) (sdkClient, error) {
		if token != "ops_GOOD" {
			return nil, classifySDK(errors.New("invalid service account token ops_LEAKY"))
		}
		return fakeSDK{seen: seen}, nil
	}
}

// fakeConnect serves the Connect endpoints for vault "Prod" holding item "Postgres".
func fakeConnect(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer connect-GOOD" {
			http.Error(w, `{"status":401,"message":"Invalid token"}`, http.StatusUnauthorized)
			return
		}
		filter := r.URL.Query().Get("filter")
		switch r.URL.Path {
		case "/v1/vaults":
			if filter == "" || filter == `title eq "Prod"` {
				reply200(t, w, []map[string]string{{"id": vaultID, "name": "Prod"}})
				return
			}
			reply200(t, w, []map[string]string{})
		case "/v1/vaults/" + vaultID + "/items":
			if filter == `title eq "Postgres"` {
				reply200(t, w, []map[string]string{{"id": itemID}})
				return
			}
			reply200(t, w, []map[string]string{})
		case "/v1/vaults/" + vaultID + "/items/" + itemID:
			reply200(t, w, map[string]any{"fields": []map[string]any{
				{"id": "password", "label": "password", "value": "pg-pass"},
				{"id": "f1", "label": "username", "value": "root", "section": map[string]string{"id": "s1", "label": "admin"}},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func reply200(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encoding fake answer: %v", err)
	}
}

func invoke(t *testing.T, h *handler, test bool, req request) (int, map[string]any, string) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/secrets-1password/get", bytes.NewReader(payload))
	if test {
		h.handleTest(rec, r)
	} else {
		h.handleGet(rec, r)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("answer is not JSON: %s", rec.Body)
	}
	return rec.Code, body, rec.Body.String()
}

func got(body map[string]any) string {
	data, _ := body["data"].(map[string]any)
	s, _ := data["value"].(string)
	return s
}

func TestServiceAccountResolvesOpReferences(t *testing.T) {
	var seen []string
	h := &handler{sa: &serviceAccountResolver{newClient: sdkWith(&seen)}, connect: newConnectResolver()}
	if status, body, raw := invoke(t, h, false, request{Credentials: "ops_GOOD", Path: "Prod/Postgres"}); status != 200 || got(body) != "pg-pass" {
		t.Errorf("default field: %d %s", status, raw)
	}
	if status, body, raw := invoke(t, h, false, request{Credentials: "ops_GOOD", Path: "Prod/Postgres/admin", Field: "username"}); status != 200 || got(body) != "root" {
		t.Errorf("section field: %d %s", status, raw)
	}
	if strings.Join(seen, ",") != "op://Prod/Postgres/password,op://Prod/Postgres/admin/username" {
		t.Errorf("SDK saw %v", seen)
	}
}

func TestServiceAccountFailuresAreScrubbed(t *testing.T) {
	var seen []string
	h := &handler{sa: &serviceAccountResolver{newClient: sdkWith(&seen)}, connect: newConnectResolver()}
	status, body, raw := invoke(t, h, false, request{Credentials: "ops_LEAKY", Path: "Prod/Postgres"})
	if status != 403 || body["code"] != "secrets_1password.denied" || strings.Contains(raw, "LEAKY") {
		t.Errorf("bad token: %d %s", status, raw)
	}
	status, body, raw = invoke(t, h, false, request{Credentials: "ops_GOOD", Path: "Prod/Missing"})
	if status != 404 || body["code"] != "secrets_1password.not_found" || strings.Contains(raw, "matched") {
		t.Errorf("missing item: %d %s", status, raw)
	}
}

func TestConnectReadsByTitleAndSection(t *testing.T) {
	srv := fakeConnect(t)
	h := newHandler()
	conf := map[string]string{"mode": "connect", "connect_url": srv.URL, "allow_loopback": "true", "allow_insecure_http": "true"}
	if status, body, raw := invoke(t, h, false, request{Config: conf, Credentials: "connect-GOOD", Path: "Prod/Postgres"}); status != 200 || got(body) != "pg-pass" {
		t.Errorf("default field: %d %s", status, raw)
	}
	if status, body, raw := invoke(t, h, false, request{Config: conf, Credentials: "connect-GOOD", Path: "Prod/Postgres/admin", Field: "username"}); status != 200 || got(body) != "root" {
		t.Errorf("section field: %d %s", status, raw)
	}
	if status, _, raw := invoke(t, h, false, request{Config: conf, Credentials: "connect-GOOD", Path: "Prod/Missing"}); status != 404 {
		t.Errorf("missing item: %d %s", status, raw)
	}
	if status, _, raw := invoke(t, h, true, request{Config: conf, Credentials: "connect-BAD"}); status != 403 {
		t.Errorf("bad token test: %d %s", status, raw)
	}
	if status, _, raw := invoke(t, h, true, request{Config: conf, Credentials: "connect-GOOD"}); status != 200 {
		t.Errorf("good token test: %d %s", status, raw)
	}
}

// TestServiceAccountClientIsReused: one SDK client per token serves many calls, since starting
// one boots the WebAssembly core; a refused token is not cached.
func TestServiceAccountClientIsReused(t *testing.T) {
	var seen []string
	starts := 0
	factory := sdkWith(&seen)
	h := &handler{sa: &serviceAccountResolver{newClient: func(ctx context.Context, token string) (sdkClient, error) {
		starts++
		return factory(ctx, token)
	}}, connect: newConnectResolver()}
	for range 3 {
		if status, _, raw := invoke(t, h, false, request{Credentials: "ops_GOOD", Path: "Prod/Postgres"}); status != 200 {
			t.Fatalf("%d %s", status, raw)
		}
	}
	if starts != 1 {
		t.Errorf("the SDK client started %d times for one token, want 1", starts)
	}
	invoke(t, h, false, request{Credentials: "ops_BAD", Path: "Prod/Postgres"})
	invoke(t, h, false, request{Credentials: "ops_BAD", Path: "Prod/Postgres"})
	if starts != 3 {
		t.Errorf("a refused token was cached: %d starts", starts)
	}
}

// TestConnectLoopbackAndPlainHTTPNeedOptIns: without the opt-ins an http Connect server is refused
// before any dial, and the host itself is refused at the dial.
func TestConnectLoopbackAndPlainHTTPNeedOptIns(t *testing.T) {
	srv := fakeConnect(t)
	h := newHandler()
	strict := map[string]string{"mode": "connect", "connect_url": srv.URL}
	if status, body, raw := invoke(t, h, true, request{Config: strict, Credentials: "connect-GOOD"}); status != 400 || body["code"] != "secrets_1password.insecure_http_refused" {
		t.Fatalf("plain http without opt-in: %d %s", status, raw)
	}
	strict["allow_insecure_http"] = "true"
	if status, _, raw := invoke(t, h, true, request{Config: strict, Credentials: "connect-GOOD"}); status != 502 {
		t.Fatalf("loopback without opt-in: %d %s", status, raw)
	}
}

func TestRequestValidation(t *testing.T) {
	h := newHandler()
	cases := []struct {
		req  request
		code string
	}{
		{request{Credentials: "ops_GOOD", Path: "only-vault"}, "secrets_1password.invalid_path"},
		{request{Credentials: "ops_GOOD", Path: "Prod/../x"}, "secrets_1password.invalid_path"},
		{request{Path: "Prod/Postgres"}, "secrets_1password.credentials_missing"},
		{request{Config: map[string]string{"mode": "connect"}, Credentials: "x", Path: "Prod/Postgres"}, "secrets_1password.invalid_config"},
	}
	for _, tc := range cases {
		if status, body, raw := invoke(t, h, false, tc.req); status != 400 || body["code"] != tc.code {
			t.Errorf("%+v: %d %s", tc.req, status, raw)
		}
	}
}
