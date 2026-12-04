// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/egress"
)

// TestFetchRefusesLoopbackAndMetadataRepositories guards the SSRF dial check: a definition
// pointed at this host or a cloud metadata address is refused before any request leaves.
func TestFetchRefusesLoopbackAndMetadataRepositories(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer srv.Close()
	for _, u := range []string{srv.URL + "/r.git", "http://169.254.169.254/r.git", "http://[::1]:9/r.git"} {
		_, err := fetchCommit(context.Background(), t.TempDir(), u, nil, "main", defaultFetchLimits())
		if err == nil || !strings.Contains(err.Error(), "egress") {
			t.Errorf("%s: err = %v, want an egress refusal", u, err)
		}
	}
	if hits != 0 {
		t.Fatalf("the loopback server was reached %d times", hits)
	}
}

// TestFetchFollowsNoRedirectIntoMetadata: an allow-listed first hop that redirects to the
// metadata service is refused at the second dial.
func TestFetchFollowsNoRedirectIntoMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/", http.StatusFound)
	}))
	defer srv.Close()
	t.Setenv(egress.GitAllowEnv, "127.0.0.0/8")
	_, err := fetchCommit(context.Background(), t.TempDir(), srv.URL+"/r.git", nil, "main", defaultFetchLimits())
	if err == nil || !strings.Contains(err.Error(), "not an allowed address") {
		t.Fatalf("err = %v, want the redirect refused", err)
	}
}
