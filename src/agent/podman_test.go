// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// The agent holds podman_request to the same allow-list as the host, so a patched or
// compromised server still cannot reach the container, exec or system endpoints.
func TestPodmanCheckMatchesTheHostAllowList(t *testing.T) {
	ok := []PodmanPayload{
		{Method: "GET", Path: "/_ping"},
		{Method: "GET", Path: "/pods/json"},
		{Method: "GET", Path: "/pods/web-1/json"},
		{Method: "POST", Path: "/pods/web/restart"},
		{Method: "DELETE", Path: "/pods/web", Query: "force=true"},
		{Method: "GET", Path: "/generate/kube", Query: "names=web"},
		{Method: "POST", Path: "/play/kube", Query: "start=true&replace=false", Body: []byte("kind: Pod\n")},
		{Method: "DELETE", Path: "/play/kube", Query: "force=false", Body: []byte("kind: Pod\n")},
	}
	for _, in := range ok {
		if err := podmanCheck(in); err != nil {
			t.Errorf("%s %s?%s refused: %v", in.Method, in.Path, in.Query, err)
		}
	}
	refused := []PodmanPayload{
		{Method: "GET", Path: "/containers/json"},
		{Method: "POST", Path: "/containers/create"},
		{Method: "POST", Path: "/exec/x/start"},
		{Method: "POST", Path: "/pods/web/exec"},
		{Method: "GET", Path: "/pods/../info"},
		{Method: "GET", Path: "/pods//json"},
		{Method: "GET", Path: "http://evil/pods/json"},
		{Method: "DELETE", Path: "/pods/web", Query: "force=1"},
		{Method: "GET", Path: "/generate/kube", Query: "names=web&names=db"},
		{Method: "POST", Path: "/play/kube", Query: "network=host"},
		{Method: "POST", Path: "/play/kube", Body: make([]byte, PodmanMaxRequestBody+1)},
		{Method: "GET", Path: "/_ping", Body: []byte("x")},
	}
	for _, in := range refused {
		if err := podmanCheck(in); err == nil {
			t.Errorf("%s %s?%s was allowed", in.Method, in.Path, in.Query)
		}
	}
}

func TestPodmanDoProxiesUnderThePrefix(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			body = []byte("<unreadable>")
		}
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+r.Header.Get("Content-Type")+" "+string(body))
		mu.Unlock()
		w.Header().Set("Libpod-API-Version", "5.2.0")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v4.0.0/libpod/pods/gone/json" {
			w.WriteHeader(http.StatusNotFound)
			podmanSay(w, `{"message":"no such pod"}`)
			return
		}
		podmanSay(w, `{"ok":true}`)
	}))
	defer srv.Close()

	reply := podmanDo(t.Context(), srv.Client(), srv.URL, PodmanPayload{
		Method: "POST", Path: "/play/kube", Query: "start=true", ContentType: "text/plain", Body: []byte("kind: Pod\n")})
	if !reply.Success || reply.Status != 200 || string(reply.Body) != `{"ok":true}` || reply.APIVersion != "5.2.0" ||
		reply.ContentType != "application/json" {
		t.Fatalf("reply %+v", reply)
	}
	if want := "POST /v4.0.0/libpod/play/kube?start=true application/yaml kind: Pod\n"; seen[0] != want {
		t.Fatalf("libpod saw %q, want %q", seen[0], want)
	}

	// A libpod 404 is a successful round trip; the plugin reads the status.
	reply = podmanDo(t.Context(), srv.Client(), srv.URL, PodmanPayload{Method: "GET", Path: "/pods/gone/json"})
	if !reply.Success || reply.Status != 404 || !strings.Contains(string(reply.Body), "no such pod") {
		t.Fatalf("404 reply %+v", reply)
	}

	// Refused before anything is dialled.
	reply = podmanDo(t.Context(), srv.Client(), srv.URL, PodmanPayload{Method: "GET", Path: "/containers/json"})
	if reply.Success || reply.ErrorCode != PodmanErrNotAllowed || len(seen) != 2 {
		t.Fatalf("unlisted call reply %+v after %d requests", reply, len(seen))
	}
}

func TestPodmanDoCapsTheReply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		podmanSay(w, strings.Repeat("x", podmanMaxReplyBody+10))
	}))
	defer srv.Close()
	reply := podmanDo(t.Context(), srv.Client(), srv.URL, PodmanPayload{Method: "GET", Path: "/pods/json"})
	if reply.Success || reply.ErrorCode != PodmanErrUnreachable {
		t.Fatalf("oversized reply %d bytes, %+v", len(reply.Body), reply.ErrorCode)
	}
}

func TestPodmanSocketPicksTheFirstThatExists(t *testing.T) {
	if _, ok := firstPodmanSocket([]string{"/nonexistent/podman.sock"}); ok {
		t.Fatal("a missing path was picked")
	}
}

// podmanSay writes a fixture body; a failed write only fails the test reading it.
func podmanSay(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		return
	}
}
