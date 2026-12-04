// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestMergePullRequestCallsEachForge: the right verb, path and credential header
// per forge, and a merged pull request clears the recorded URL so it cannot merge twice.
func TestMergePullRequestCallsEachForge(t *testing.T) {
	cases := []struct {
		kind   forgeKind
		prefix string
		method string
		path   string
		header string
		value  string
		url    string
	}{
		{forgeGitHub, "", http.MethodPut, "/repos/acme/app/pulls/7/merge", "Authorization", "Bearer tok-secret-123", "https://github.com/acme/app/pull/7"},
		{forgeGitLab, "/api/v4", http.MethodPut, "/api/v4/projects/acme%2Fapp/merge_requests/7/merge", "Private-Token", "tok-secret-123", "https://gitlab.example/acme/app/-/merge_requests/7"},
		{forgeGitea, "/api/v1", http.MethodPost, "/api/v1/repos/acme/app/pulls/7/merge", "Authorization", "token tok-secret-123", "https://gitea.example/acme/app/pulls/7"},
	}
	for _, tc := range cases {
		t.Run(string(tc.kind), func(t *testing.T) {
			bare, _ := bareRemote(t)
			svc, _, database := newWritebackService(t, bare, WritebackPullRequest)
			mustExec(t, database, `UPDATE gitops_stack_sources SET last_pull_request_url = ? WHERE stack_id = 'stack-1'`, tc.url)
			var gotMethod, gotPath, gotAuth string
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				gotMethod, gotPath, gotAuth = r.Method, r.URL.EscapedPath(), r.Header.Get(tc.header)
				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(srv.Close)
			svc.wb.forgeFor = func(string) (forgeAPI, error) {
				return forgeAPI{kind: tc.kind, base: srv.URL + tc.prefix, project: "acme/app"}, nil
			}
			svc.forgeClient = srv.Client()

			res, err := svc.MergePullRequest(context.Background(), "web")
			if err != nil {
				t.Fatalf("merge: %v", err)
			}
			if gotMethod != tc.method || gotPath != tc.path || gotAuth != tc.value || res.Number != "7" {
				t.Fatalf("forge saw %s %s %s=%q, result %+v", gotMethod, gotPath, tc.header, gotAuth, res)
			}
			if _, err := svc.MergePullRequest(context.Background(), "web"); !errors.Is(err, ErrMergeNoPullRequest) {
				t.Fatalf("second merge: %v, want ErrMergeNoPullRequest", err)
			}
			if calls != 1 {
				t.Fatalf("forge called %d times, want 1", calls)
			}
		})
	}
}

// TestMergePullRequestRefusesWithoutAnOpenPullRequest: nothing recorded means
// no forge call at all.
func TestMergePullRequestRefusesWithoutAnOpenPullRequest(t *testing.T) {
	bare, _ := bareRemote(t)
	svc, _, _ := newWritebackService(t, bare, WritebackPullRequest)
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	t.Cleanup(srv.Close)
	svc.forgeClient = srv.Client()
	if _, err := svc.MergePullRequest(context.Background(), "web"); !errors.Is(err, ErrMergeNoPullRequest) {
		t.Fatalf("got %v, want ErrMergeNoPullRequest", err)
	}
	if called {
		t.Fatal("the forge was called without a recorded pull request")
	}
}

// TestMergePullRequestMapsTheForgesRefusal: not mergeable and a refused credential
// are told apart, the URL stays recorded, and the token never reaches the error.
func TestMergePullRequestMapsTheForgesRefusal(t *testing.T) {
	cases := []struct {
		status int
		want   error
	}{
		{http.StatusMethodNotAllowed, ErrMergeRefused},
		{http.StatusConflict, ErrMergeRefused},
		{http.StatusUnauthorized, ErrMergeForgeDenied},
		{http.StatusForbidden, ErrMergeForgeDenied},
	}
	for _, tc := range cases {
		bare, _ := bareRemote(t)
		svc, _, database := newWritebackService(t, bare, WritebackPullRequest)
		mustExec(t, database, `UPDATE gitops_stack_sources SET last_pull_request_url = 'https://github.com/acme/app/pull/7' WHERE stack_id = 'stack-1'`)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			if _, err := w.Write([]byte(`{"message":"Pull Request is not mergeable tok-secret-123"}`)); err != nil {
				t.Error(err)
			}
		}))
		svc.wb.forgeFor = func(string) (forgeAPI, error) {
			return forgeAPI{kind: forgeGitHub, base: srv.URL, project: "acme/app"}, nil
		}
		svc.forgeClient = srv.Client()
		_, err := svc.MergePullRequest(context.Background(), "web")
		srv.Close()
		if !errors.Is(err, tc.want) {
			t.Fatalf("status %d: got %v, want %v", tc.status, err, tc.want)
		}
		if strings.Contains(err.Error(), "tok-secret-123") {
			t.Fatalf("status %d: the error leaks the token: %v", tc.status, err)
		}
		src, serr := svc.StackSourceFor(context.Background(), "web")
		if serr != nil || src.LastPullRequestURL == "" {
			t.Fatalf("a refused merge cleared the recorded pull request: %+v %v", src, serr)
		}
	}
}

func TestPullRequestNumberReadsEachForgeURL(t *testing.T) {
	for _, u := range []string{"https://github.com/a/b/pull/12", "https://gitlab.x/a/b/-/merge_requests/12", "https://gitea.x/a/b/pulls/12"} {
		if n, err := pullRequestNumber(u); err != nil || n != "12" {
			t.Fatalf("%s: %q %v", u, n, err)
		}
	}
	for _, u := range []string{"", "https://github.com/a/b", "https://github.com/a/b/pull/../x"} {
		if _, err := pullRequestNumber(u); !errors.Is(err, ErrMergeNoPullRequest) {
			t.Fatalf("%q: %v", u, err)
		}
	}
}
