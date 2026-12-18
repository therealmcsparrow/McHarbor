// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const goodIdentity = `{"client_id":"mi-1","client_secret":"cs-SECRET"}`

// fakeInfisical serves universal-auth login and the raw secret read for project p1, env prod.
func fakeInfisical(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/universal-auth/login":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["clientId"] != "mi-1" || body["clientSecret"] != "cs-SECRET" {
				http.Error(w, `{"message":"Invalid credentials for `+body["clientSecret"]+`"}`, http.StatusUnauthorized)
				return
			}
			answer(t, w, map[string]any{"accessToken": "at-1", "expiresIn": 7200})
		case strings.HasPrefix(r.URL.Path, "/api/v3/secrets/raw/"):
			if r.Header.Get("Authorization") != "Bearer at-1" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			q := r.URL.Query()
			if q.Get("workspaceId") != "p1" || q.Get("environment") != "prod" {
				http.Error(w, "wrong project", http.StatusForbidden)
				return
			}
			name := strings.TrimPrefix(r.URL.Path, "/api/v3/secrets/raw/")
			switch q.Get("secretPath") + "|" + name {
			case "/|DB_PASSWORD":
				answer(t, w, map[string]any{"secret": map[string]any{"secretKey": name, "secretValue": "pw-root"}})
			case "/backend/db|DB_PASSWORD":
				answer(t, w, map[string]any{"secret": map[string]any{"secretKey": name, "secretValue": "pw-nested"}})
			case "/|CONFIG":
				answer(t, w, map[string]any{"secret": map[string]any{"secretKey": name, "secretValue": `{"user":"app","port":5432}`}})
			default:
				http.Error(w, `{"message":"Secret not found"}`, http.StatusNotFound)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func answer(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encoding fake answer: %v", err)
	}
}

func run(t *testing.T, test bool, req request) (int, map[string]any, string) {
	t.Helper()
	h := &handler{client: newInfisicalClient()}
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/secrets-infisical/get", bytes.NewReader(payload))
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

// conf opts into loopback and plain HTTP, because the httptest fake listens on http://127.0.0.1.
func conf(site string) map[string]string {
	return map[string]string{"site_url": site, "project_id": "p1", "environment": "prod",
		"allow_loopback": "true", "allow_insecure_http": "true"}
}

// TestLoopbackAndPlainHTTPNeedOptIns: without the opt-ins an http site is refused before any
// dial, and the host itself is refused at the dial.
func TestLoopbackAndPlainHTTPNeedOptIns(t *testing.T) {
	srv := fakeInfisical(t)
	strict := map[string]string{"site_url": srv.URL, "project_id": "p1", "environment": "prod"}
	if status, body, raw := run(t, true, request{Config: strict, Credentials: goodIdentity}); status != 400 || body["code"] != "secrets_infisical.insecure_http_refused" {
		t.Fatalf("plain http without opt-in: %d %s", status, raw)
	}
	strict["allow_insecure_http"] = "true"
	if status, _, raw := run(t, true, request{Config: strict, Credentials: goodIdentity}); status != 502 {
		t.Fatalf("loopback without opt-in: %d %s", status, raw)
	}
}

func valueOf(body map[string]any) string {
	data, _ := body["data"].(map[string]any)
	s, _ := data["value"].(string)
	return s
}

func TestGetReadsRootAndNestedSecrets(t *testing.T) {
	srv := fakeInfisical(t)
	if status, body, raw := run(t, false, request{Config: conf(srv.URL), Credentials: goodIdentity, Path: "DB_PASSWORD"}); status != 200 || valueOf(body) != "pw-root" {
		t.Errorf("root: %d %s", status, raw)
	}
	if status, body, raw := run(t, false, request{Config: conf(srv.URL), Credentials: goodIdentity, Path: "backend/db/DB_PASSWORD"}); status != 200 || valueOf(body) != "pw-nested" {
		t.Errorf("nested: %d %s", status, raw)
	}
}

func TestGetPicksAJSONField(t *testing.T) {
	srv := fakeInfisical(t)
	status, body, raw := run(t, false, request{Config: conf(srv.URL), Credentials: goodIdentity, Path: "CONFIG", Field: "port"})
	if status != 200 || valueOf(body) != "5432" {
		t.Fatalf("%d %s", status, raw)
	}
}

func TestGetMapsFailures(t *testing.T) {
	srv := fakeInfisical(t)
	cases := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"unknown secret", request{Config: conf(srv.URL), Credentials: goodIdentity, Path: "NOPE"}, 404, "secrets_infisical.not_found"},
		{"bad identity", request{Config: conf(srv.URL), Credentials: `{"client_id":"mi-1","client_secret":"LEAKY"}`, Path: "DB_PASSWORD"}, 403, "secrets_infisical.denied"},
		{"token as credentials", request{Config: conf(srv.URL), Credentials: "plain-token", Path: "DB_PASSWORD"}, 400, "secrets_infisical.invalid_credentials"},
		{"no project", request{Config: map[string]string{"site_url": srv.URL, "allow_insecure_http": "true"}, Credentials: goodIdentity, Path: "X"}, 400, "secrets_infisical.invalid_config"},
		{"parent path", request{Config: conf(srv.URL), Credentials: goodIdentity, Path: "../X"}, 400, "secrets_infisical.invalid_path"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body, raw := run(t, false, tc.req)
			if status != tc.status || body["code"] != tc.code || strings.Contains(raw, "LEAKY") {
				t.Fatalf("got %d %s, want %d %s", status, raw, tc.status, tc.code)
			}
		})
	}
}

func TestTestSignsIn(t *testing.T) {
	srv := fakeInfisical(t)
	if status, _, raw := run(t, true, request{Config: conf(srv.URL), Credentials: goodIdentity}); status != 200 {
		t.Fatalf("%d %s", status, raw)
	}
	if status, _, _ := run(t, true, request{Config: conf(srv.URL), Credentials: `{"client_id":"x","client_secret":"y"}`}); status != 403 {
		t.Fatalf("a wrong identity passed the test: %d", status)
	}
}
