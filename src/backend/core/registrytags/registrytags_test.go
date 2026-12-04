// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registrytags

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRepository(t *testing.T) {
	cases := map[string]Repository{
		"nginx":                     {Host: dockerHubHost, Path: "library/nginx"},
		"grafana/grafana":           {Host: dockerHubHost, Path: "grafana/grafana"},
		"docker.io/library/redis":   {Host: dockerHubHost, Path: "library/redis"},
		"ghcr.io/org/app":           {Host: "ghcr.io", Path: "org/app"},
		"localhost/app":             {Host: "localhost", Path: "app"},
		"registry.local:5000/a/b/c": {Host: "registry.local:5000", Path: "a/b/c"},
	}
	for in, want := range cases {
		got, err := ParseRepository(in)
		if err != nil || got != want {
			t.Errorf("ParseRepository(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	if _, err := ParseRepository("nginx@sha256:x"); err == nil {
		t.Error("a digest reference is not a repository")
	}
}

// registry serves a bearer-protected, two-page tag list the way Docker Hub does.
func registry(t *testing.T, wantUser string) (*httptest.Server, *int) {
	t.Helper()
	tokenCalls := 0
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			tokenCalls++
			if user, _, _ := r.BasicAuth(); user != wantUser {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.URL.Query().Get("scope") != "repository:org/app:pull" {
				t.Errorf("scope = %q", r.URL.Query().Get("scope"))
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"}) //nolint:errcheck // test server
		case r.Header.Get("Authorization") != "Bearer tok":
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token",service="test"`)
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Query().Get("last") == "":
			w.Header().Set("Link", `</v2/org/app/tags/list?n=1000&last=1.1>; rel="next"`)
			_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"1.0", "1.1"}}) //nolint:errcheck // test server
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"1.2"}}) //nolint:errcheck // test server
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &tokenCalls
}

func TestListTagsFollowsBearerChallengeAndPages(t *testing.T) {
	srv, tokenCalls := registry(t, "op")
	c := Client{HTTP: srv.Client()}
	host := strings.TrimPrefix(srv.URL, "https://")
	tags, err := c.ListTags(context.Background(), Repository{Host: host, Path: "org/app"}, Credentials{Username: "op", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(tags, ",") != "1.0,1.1,1.2" || *tokenCalls != 1 {
		t.Fatalf("tags = %v, token calls = %d", tags, *tokenCalls)
	}
}

func TestListTagsReportsRefusedCredentials(t *testing.T) {
	srv, _ := registry(t, "op")
	c := Client{HTTP: srv.Client()}
	host := strings.TrimPrefix(srv.URL, "https://")
	_, err := c.ListTags(context.Background(), Repository{Host: host, Path: "org/app"}, Credentials{Username: "intruder"})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("want ErrUnauthorized, got %v", err)
	}
}

func TestAuthorizeRefusesAPlainHTTPRealm(t *testing.T) {
	_, err := Client{}.authorize(context.Background(), `Bearer realm="http://evil.example/token"`, Repository{Path: "a/b"}, Credentials{Username: "u", Password: "p"})
	if err == nil || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("an http realm must be refused before credentials are sent, got %v", err)
	}
}

func TestResolveLinkStaysOnTheHost(t *testing.T) {
	if got := resolveLink("https://r.example/v2/a/tags/list", `<https://other.example/v2/a/tags/list?last=x>; rel="next"`); got != "" {
		t.Fatalf("a Link to another host must not be followed, got %q", got)
	}
	if got := resolveLink("https://r.example/v2/a/tags/list", `</v2/a/tags/list?last=x>; rel="next"`); got != "https://r.example/v2/a/tags/list?last=x" {
		t.Fatalf("relative Link resolved to %q", got)
	}
}
