// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// exchangeServer records each workload exchange and answers with a key.
type exchangeServer struct {
	*httptest.Server
	mu     sync.Mutex
	auth   []string
	bodies []map[string]any
}

func newExchangeServer(t *testing.T) *exchangeServer {
	t.Helper()
	s := &exchangeServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/auth/workload/exchange" {
			http.NotFound(w, r)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("exchange body: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("exchange body: %v", err)
		}
		s.mu.Lock()
		s.auth = append(s.auth, r.Header.Get("Authorization"))
		s.bodies = append(s.bodies, body)
		s.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		ok(w, map[string]any{"id": "wk1", "key": "mch_workload", "policyName": "deploy", "expiresAt": "2026-12-21T10:15:00Z"})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *exchangeServer) run(t *testing.T, key string, args ...string) (int, string, string) {
	t.Helper()
	return run(t, &fakeServer{Server: s.Server}, key, args...)
}

// TestOIDCExchangeSendsTheTokenWithoutAnAPIKey guards the CI contract of the OIDC path: the token
// file's content is sent trimmed, no API key travels even when one is set, the policy's lifetime
// applies unless --ttl is given, and stdout carries only the key.
func TestOIDCExchangeSendsTheTokenWithoutAnAPIKey(t *testing.T) {
	s := newExchangeServer(t)
	file := filepath.Join(t.TempDir(), "id-token")
	if err := os.WriteFile(file, []byte("  eyJ.payload.sig\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := s.run(t, goodKey, "token", "exchange", "--oidc-token-file", file, "--policy", "deploy")
	if code != 0 || stdout != "mch_workload\n" {
		t.Fatalf("exit %d stdout %q stderr %q; want only the key", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "deploy") {
		t.Errorf("stderr %q does not name the trust policy", stderr)
	}
	if s.auth[0] != "" {
		t.Fatalf("Authorization %q sent with an OIDC exchange; the token is the credential", s.auth[0])
	}
	body := s.bodies[0]
	if body["token"] != "eyJ.payload.sig" || body["policy"] != "deploy" {
		t.Fatalf("body %v: want the trimmed token and the policy", body)
	}
	if _, sent := body["ttlMinutes"]; sent {
		t.Fatalf("ttlMinutes sent without --ttl: %v", body)
	}

	if code, _, stderr := s.run(t, "", "token", "exchange", "--oidc-token-file", file, "--ttl", "5m"); code != 0 {
		t.Fatalf("no API key configured: exit %d %q", code, stderr)
	}
	if got := s.bodies[1]["ttlMinutes"]; got != float64(5) {
		t.Fatalf("ttlMinutes = %v, want 5", got)
	}
}

// TestOIDCExchangeFromGitLabReadsTheIDTokenVariable covers --oidc-from-env gitlab.
func TestOIDCExchangeFromGitLabReadsTheIDTokenVariable(t *testing.T) {
	s := newExchangeServer(t)
	t.Setenv(gitlabTokenEnv, "gl.token.value")
	if code, _, stderr := s.run(t, "", "token", "exchange", "--oidc-from-env", "gitlab"); code != 0 {
		t.Fatalf("exit %d %q", code, stderr)
	}
	if s.bodies[0]["token"] != "gl.token.value" {
		t.Fatalf("token = %v", s.bodies[0]["token"])
	}
	t.Setenv(gitlabTokenEnv, "")
	if code, _, stderr := s.run(t, "", "token", "exchange", "--oidc-from-env", "gitlab"); code != ExitUsage || !strings.Contains(stderr, gitlabTokenEnv) {
		t.Fatalf("empty variable: exit %d %q; want a usage error naming %s", code, stderr, gitlabTokenEnv)
	}
}

// TestOIDCExchangeFromGitHubAsksTheRunnerForTheAudience covers --oidc-from-env github: the runner's
// request token goes as a bearer header to the runner's https URL with the audience added.
func TestOIDCExchangeFromGitHubAsksTheRunnerForTheAudience(t *testing.T) {
	s := newExchangeServer(t)
	var gotAuth, gotAudience string
	runner := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotAudience = r.Header.Get("Authorization"), r.URL.Query().Get("audience")
		if err := json.NewEncoder(w).Encode(map[string]string{"value": "gh.token.value"}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(runner.Close)
	saved := githubTokenClient
	githubTokenClient = runner.Client()
	t.Cleanup(func() { githubTokenClient = saved })
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", runner.URL+"/token?api-version=2.0")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "runner-secret")

	if code, _, stderr := s.run(t, "", "token", "exchange", "--oidc-from-env", "github", "--audience", "mcharbor-prod"); code != 0 {
		t.Fatalf("exit %d %q", code, stderr)
	}
	if gotAuth != "bearer runner-secret" || gotAudience != "mcharbor-prod" {
		t.Fatalf("runner saw auth %q audience %q", gotAuth, gotAudience)
	}
	if s.bodies[0]["token"] != "gh.token.value" {
		t.Fatalf("exchanged token = %v, want the runner's", s.bodies[0]["token"])
	}

	if code, _, stderr := s.run(t, "", "token", "exchange", "--oidc-from-env", "github"); code != 0 || gotAudience != s.URL {
		t.Fatalf("default audience %q (exit %d %q), want the server address %s", gotAudience, code, stderr, s.URL)
	}

	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "http://runner.invalid/token")
	if code, _, stderr := s.run(t, "", "token", "exchange", "--oidc-from-env", "github"); code != ExitUsage || !strings.Contains(stderr, "https") {
		t.Fatalf("http runner URL: exit %d %q; want a usage error", code, stderr)
	}
}

// TestOIDCExchangeRefusesKeyNarrowingFlags: the trust policy sets the grant, so the parent-key
// narrowing flags are refused locally rather than silently ignored.
func TestOIDCExchangeRefusesKeyNarrowingFlags(t *testing.T) {
	s := newExchangeServer(t)
	file := filepath.Join(t.TempDir(), "id-token")
	if err := os.WriteFile(file, []byte("a.b.c"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, extra := range [][]string{{"--scope", "stacks.view"}, {"--allow-cidr", "10.0.0.0/8"}, {"--oidc-from-env", "gitlab"}, {"--ttl", "61m"}} {
		args := append([]string{"token", "exchange", "--oidc-token-file", file}, extra...)
		if code, _, _ := s.run(t, "", args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want a usage error", extra, code)
		}
	}
	if len(s.bodies) != 0 {
		t.Fatalf("%d requests sent for refused invocations", len(s.bodies))
	}
}
