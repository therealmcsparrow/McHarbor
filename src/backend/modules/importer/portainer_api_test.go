// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/egress"
)

const testToken = "ptr_SuperSecretToken123"

// loopbackAllowed lets a test reach httptest on 127.0.0.1; production keeps loopback refused.
var loopbackAllowed = egress.Policy{Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}}

func portainerServer(t *testing.T, version string, oldStatus bool) *httptest.Server {
	t.Helper()
	write := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(v); err != nil {
			t.Error(err)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/system/version":
			if oldStatus {
				http.NotFound(w, r)
				return
			}
			write(w, map[string]string{"ServerVersion": version})
		case "/api/status":
			write(w, map[string]string{"Version": version})
		case "/api/endpoints":
			write(w, []map[string]any{{"Id": 1, "Name": "local", "Type": 1}, {"Id": 2, "Name": "k8s", "Type": 5}})
		case "/api/stacks":
			write(w, []map[string]any{
				{"Id": 1, "Name": "web", "Type": 2, "EndpointId": 1, "Env": []map[string]string{{"name": "DB_PASSWORD", "value": "s3cret"}, {"name": "TZ", "value": "UTC"}}},
				{"Id": 2, "Name": "swarmy", "Type": 1, "EndpointId": 1},
				{"Id": 3, "Name": "kube", "Type": 3, "EndpointId": 2, "Namespace": "default"},
				{"Id": 4, "Name": "gitstack", "Type": 2, "EndpointId": 1, "GitConfig": map[string]any{
					"URL": "https://user:pw@git.example.com/repo.git", "ReferenceName": "refs/heads/main", "ConfigFilePath": "deploy/compose.yml",
					"Authentication": map[string]any{"Username": "user"}}},
			})
		case "/api/stacks/1/file":
			write(w, map[string]string{"StackFileContent": "services:\n  web:\n    image: nginx\n"})
		case "/api/stacks/4/file":
			w.WriteHeader(http.StatusConflict)
		case "/api/registries":
			write(w, []map[string]any{{"Id": 1, "Name": "ghcr", "URL": "ghcr.io", "Username": "me", "Password": "", "Authentication": true}})
		default:
			http.NotFound(w, r)
		}
	})
	return httptest.NewServer(mux)
}

// TestPortainerAPIScanListsEverythingAndSkipsWithReasons: compose stacks come with their file and
// env, Swarm and Kubernetes stacks are listed with a reason, Git sources lose their credential,
// and a registry always needs its password because the API never returns one.
func TestPortainerAPIScanListsEverythingAndSkipsWithReasons(t *testing.T) {
	for _, old := range []bool{false, true} {
		srv := portainerServer(t, "2.19.4", old)
		st, err := portainerAPISource{policy: loopbackAllowed}.Scan(context.Background(), ScanInput{URL: srv.URL, Token: testToken})
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
		if st.Version != "2.19.4" || st.Endpoints["2"] != "k8s" {
			t.Fatalf("version/endpoints: %+v", st)
		}
		byName := map[string]StagedItem{}
		for _, it := range st.Items {
			byName[it.Name] = it
		}
		if !strings.Contains(byName["web"].Compose, "nginx") || !strings.Contains(byName["web"].Env, "DB_PASSWORD=s3cret") {
			t.Fatalf("web: %+v", byName["web"])
		}
		if byName["swarmy"].SkipReason != "" || byName["swarmy"].StackType != StackSwarm ||
			byName["kube"].SkipReason != "" || byName["kube"].StackType != StackKubernetes {
			t.Fatalf("swarm and kubernetes stacks are staged for a stack-import plugin: %+v %+v", byName["swarmy"], byName["kube"])
		}
		g := byName["gitstack"]
		if g.Git == nil || strings.Contains(g.Git.URL, "pw") || g.Git.Branch != "refs/heads/main" || !g.Git.HasCredentials {
			t.Fatalf("git: %+v", g.Git)
		}
		if codes(g.Notes)["git_unsaved_changes"] != 1 {
			t.Fatalf("409 on the file must be a named blocking note: %v", g.Notes)
		}
		r := byName["ghcr"]
		if r.Kind != KindRegistry || !r.Registry.NeedsPassword || r.Registry.Password != "" {
			t.Fatalf("registry: %+v", r.Registry)
		}
	}
}

// TestPortainerAPIRefusesUnknownVersionsAndBadTokens: Portainer 1.x or 3.x is refused, a wrong
// token is ErrPortainerAuth, and the token never appears in any error text.
func TestPortainerAPIRefusesUnknownVersionsAndBadTokens(t *testing.T) {
	for _, v := range []string{"1.24.2", "3.0.0", ""} {
		srv := portainerServer(t, v, false)
		_, err := portainerAPISource{policy: loopbackAllowed}.Scan(context.Background(), ScanInput{URL: srv.URL, Token: testToken})
		srv.Close()
		if !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("version %q: %v", v, err)
		}
	}
	srv := portainerServer(t, "2.21.0", false)
	defer srv.Close()
	_, err := portainerAPISource{policy: loopbackAllowed}.Scan(context.Background(), ScanInput{URL: srv.URL, Token: "wrong-" + testToken})
	if !errors.Is(err, ErrPortainerAuth) {
		t.Fatalf("bad token: %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatal("the token leaked into an error")
	}
}

// TestPortainerAPIRefusedByEgress: with the production policy loopback is refused before any
// request leaves, metadata addresses too, and the error carries no token.
func TestPortainerAPIRefusedByEgress(t *testing.T) {
	srv := portainerServer(t, "2.21.0", false)
	defer srv.Close()
	for _, u := range []string{srv.URL, "http://169.254.169.254/latest", "http://[::1]:9443"} {
		_, err := portainerAPISource{}.Scan(context.Background(), ScanInput{URL: u, Token: testToken})
		if !errors.Is(err, ErrPortainerDestination) {
			t.Fatalf("%s: want ErrPortainerDestination, got %v", u, err)
		}
		if strings.Contains(err.Error(), testToken) {
			t.Fatal("the token leaked into an error")
		}
	}
	for _, u := range []string{"ftp://x", "https://user:pw@host", "notaurl", "https://h/?a=b"} {
		if _, err := (portainerAPISource{}).Scan(context.Background(), ScanInput{URL: u, Token: testToken}); !errors.Is(err, ErrPortainerDestination) {
			t.Fatalf("%s: %v", u, err)
		}
	}
	if _, err := (portainerAPISource{}).Scan(context.Background(), ScanInput{URL: "https://h", Token: testToken, CAPEM: "garbage"}); !errors.Is(err, ErrBadCA) {
		t.Fatalf("bad CA: %v", err)
	}
}

// TestPortainerAPINeverFollowsARedirectToAnotherHost: the token header would go with it.
func TestPortainerAPINeverFollowsARedirectToAnotherHost(t *testing.T) {
	var reached atomic.Bool
	leak := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Store(true)
		if r.Header.Get("X-API-Key") != "" {
			t.Error("the token reached another host")
		}
	}))
	defer leak.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(leak.URL, "127.0.0.1", "localhost", 1)+r.URL.Path, http.StatusFound)
	}))
	defer redirect.Close()
	_, err := portainerAPISource{policy: loopbackAllowed}.Scan(context.Background(), ScanInput{URL: redirect.URL, Token: testToken})
	if !errors.Is(err, ErrPortainerDestination) {
		t.Fatalf("a cross-host redirect must be refused as a destination: %v", err)
	}
	if reached.Load() {
		t.Fatal("the other host must never be contacted")
	}
}

// TestPortainerAPINeverFollowsASchemeChange: a redirect to the same host on another scheme is
// refused too, so an https token is never sent in the clear and http is never upgraded silently.
func TestPortainerAPINeverFollowsASchemeChange(t *testing.T) {
	var redirects atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirects.Add(1)
		http.Redirect(w, r, "https://"+r.Host+r.URL.Path, http.StatusFound)
	}))
	defer srv.Close()
	_, err := portainerAPISource{policy: loopbackAllowed}.Scan(context.Background(), ScanInput{URL: srv.URL, Token: testToken})
	if !errors.Is(err, ErrPortainerDestination) {
		t.Fatalf("a scheme-changing redirect must be refused as a destination: %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatal("the token leaked into an error")
	}
}
