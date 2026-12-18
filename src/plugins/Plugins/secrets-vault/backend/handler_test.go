// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	rootToken = "hvs.ROOTTOKEN"
	roleToken = "hvs.APPROLETOKEN"
)

// fakeVault serves the three Vault endpoints the plugin uses, with a KV v2 mount at "kv".
func fakeVault(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Vault-Namespace") == "forbidden-ns" {
			http.Error(w, `{"errors":["permission denied"]}`, http.StatusForbidden)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/auth/approle/login":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["role_id"] != "role" || body["secret_id"] != "sid" {
				http.Error(w, `{"errors":["invalid role or secret ID"]}`, http.StatusBadRequest)
				return
			}
			writeTestJSON(t, w, map[string]any{"auth": map[string]any{"client_token": roleToken}})
		case r.URL.Path == "/v1/auth/token/lookup-self":
			if !authorised(r) {
				http.Error(w, `{"errors":["permission denied: `+r.Header.Get("X-Vault-Token")+`"]}`, http.StatusForbidden)
				return
			}
			writeTestJSON(t, w, map[string]any{"data": map[string]any{"ttl": 3600}})
		case r.URL.Path == "/v1/kv/data/app/db":
			if !authorised(r) {
				http.Error(w, `{"errors":["permission denied"]}`, http.StatusForbidden)
				return
			}
			writeTestJSON(t, w, map[string]any{"data": map[string]any{"data": map[string]any{"password": "s3cr3t", "user": "app"}}})
		case r.URL.Path == "/v1/kv/data/app/single":
			writeTestJSON(t, w, map[string]any{"data": map[string]any{"data": map[string]any{"token": "only"}}})
		case r.URL.Path == "/v1/kv/data/app/slow":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			http.Error(w, `{"errors":[]}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func authorised(r *http.Request) bool {
	tok := r.Header.Get("X-Vault-Token")
	return tok == rootToken || tok == roleToken
}

func writeTestJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encoding fake answer: %v", err)
	}
}

type result struct {
	status int
	body   map[string]any
	raw    string
}

func call(t *testing.T, route string, req request) result {
	t.Helper()
	h := newHandler(newVaultClient())
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, route, bytes.NewReader(payload))
	if strings.HasSuffix(route, "/test") {
		h.handleTest(rec, r)
	} else {
		h.handleGet(rec, r)
	}
	raw, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("answer is not JSON: %s", raw)
	}
	return result{status: rec.Code, body: body, raw: string(raw)}
}

func value(res result) string {
	data, _ := res.body["data"].(map[string]any)
	v, _ := data["value"].(string)
	return v
}

// cfg opts into loopback and plain HTTP, because the httptest fake listens on http://127.0.0.1.
func cfg(addr string, extra map[string]string) map[string]string {
	out := map[string]string{"address": addr, "mount": "kv", "allow_loopback": "true", "allow_insecure_http": "true"}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func TestGetReadsAFieldWithAToken(t *testing.T) {
	srv := fakeVault(t)
	res := call(t, "/api/secrets-vault/get", request{Config: cfg(srv.URL, nil), Credentials: rootToken, Path: "app/db", Field: "password"})
	if res.status != http.StatusOK || value(res) != "s3cr3t" {
		t.Fatalf("got %d %s", res.status, res.raw)
	}
}

func TestGetSignsInWithAppRole(t *testing.T) {
	srv := fakeVault(t)
	res := call(t, "/api/secrets-vault/get", request{Config: cfg(srv.URL, map[string]string{"auth_method": "approle"}),
		Credentials: `{"role_id":"role","secret_id":"sid"}`, Path: "app/db", Field: "user"})
	if res.status != http.StatusOK || value(res) != "app" {
		t.Fatalf("got %d %s", res.status, res.raw)
	}
	bad := call(t, "/api/secrets-vault/get", request{Config: cfg(srv.URL, map[string]string{"auth_method": "approle"}),
		Credentials: `{"role_id":"role","secret_id":"wrong"}`, Path: "app/db"})
	if bad.status == http.StatusOK {
		t.Fatal("a wrong secret_id signed in")
	}
}

func TestGetWithoutAFieldReturnsTheOnlyValueOrJSON(t *testing.T) {
	srv := fakeVault(t)
	if res := call(t, "/api/secrets-vault/get", request{Config: cfg(srv.URL, nil), Credentials: rootToken, Path: "app/single"}); value(res) != "only" {
		t.Errorf("single field: %s", res.raw)
	}
	res := call(t, "/api/secrets-vault/get", request{Config: cfg(srv.URL, nil), Credentials: rootToken, Path: "app/db"})
	var m map[string]string
	if err := json.Unmarshal([]byte(value(res)), &m); err != nil || m["password"] != "s3cr3t" {
		t.Errorf("several fields: %s", res.raw)
	}
}

func TestGetMapsFailuresToFixedCodes(t *testing.T) {
	srv := fakeVault(t)
	cases := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"missing path", request{Config: cfg(srv.URL, nil), Credentials: rootToken, Path: "app/none"}, http.StatusNotFound, "secrets_vault.not_found"},
		{"missing field", request{Config: cfg(srv.URL, nil), Credentials: rootToken, Path: "app/db", Field: "nope"}, http.StatusNotFound, "secrets_vault.not_found"},
		{"wrong token", request{Config: cfg(srv.URL, nil), Credentials: "hvs.WRONG", Path: "app/db"}, http.StatusForbidden, "secrets_vault.denied"},
		{"server error", request{Config: cfg(srv.URL, nil), Credentials: rootToken, Path: "app/slow"}, http.StatusBadGateway, "secrets_vault.upstream_error"},
		{"parent path", request{Config: cfg(srv.URL, nil), Credentials: rootToken, Path: "app/../sys"}, http.StatusBadRequest, "secrets_vault.invalid_path"},
		{"bad address", request{Config: cfg("ftp://vault", nil), Credentials: rootToken, Path: "app/db"}, http.StatusBadRequest, "secrets_vault.invalid_config"},
		{"no credentials", request{Config: cfg(srv.URL, nil), Path: "app/db"}, http.StatusBadRequest, "secrets_vault.credentials_missing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := call(t, "/api/secrets-vault/get", tc.req)
			if res.status != tc.status || res.body["code"] != tc.code || res.body["success"] != false {
				t.Fatalf("got %d %s, want %d %s", res.status, res.raw, tc.status, tc.code)
			}
		})
	}
}

func TestErrorsNeverEchoTheToken(t *testing.T) {
	srv := fakeVault(t)
	res := call(t, "/api/secrets-vault/test", request{Config: cfg(srv.URL, nil), Credentials: "hvs.LEAKME"})
	if res.status != http.StatusForbidden || strings.Contains(res.raw, "LEAKME") {
		t.Fatalf("got %d %s", res.status, res.raw)
	}
}

func TestTestProvesTheLogin(t *testing.T) {
	srv := fakeVault(t)
	if res := call(t, "/api/secrets-vault/test", request{Config: cfg(srv.URL, nil), Credentials: rootToken}); res.status != http.StatusOK {
		t.Fatalf("got %d %s", res.status, res.raw)
	}
	res := call(t, "/api/secrets-vault/test", request{Config: cfg(srv.URL, map[string]string{"namespace": "forbidden-ns"}), Credentials: rootToken})
	if res.status != http.StatusForbidden {
		t.Fatalf("namespace refusal: got %d %s", res.status, res.raw)
	}
}
