// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

var openMoveReview = map[string]any{"secretId": "sec1", "fromFolder": "prod", "toFolder": "dev", "movedAt": "2026-12-19T10:00:00Z", "movedBy": "u1", "referenceCount": 3}

// moveReviewServer answers the list, the review read and the clear; open says whether a review exists.
func moveReviewServer(t *testing.T, open bool) (*fakeServer, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "GET /api/secrets":
			ok(w, map[string]any{"items": []map[string]any{
				{"id": "sec1", "name": "DB_PASSWORD", "scope": "global", "moveReview": true},
				{"id": "sec2", "name": "API_TOKEN", "scope": "global"},
			}, "total": 2})
		case "GET /api/secrets/sec1/move-review":
			if open {
				ok(w, openMoveReview)
				return
			}
			ok(w, nil)
		case "DELETE /api/secrets/sec1/move-review":
			ok(w, nil)
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen
}

func TestSecretsListMarksAMovedSecretForReview(t *testing.T) {
	f, _ := moveReviewServer(t, true)
	code, out, errOut := run(t, f, goodKey, "secrets", "list")
	if code != 0 {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	var flagged, plain string
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(line, "DB_PASSWORD"):
			flagged = line
		case strings.Contains(line, "API_TOKEN"):
			plain = line
		}
	}
	if !strings.Contains(flagged, "review links") || strings.Contains(plain, "review links") {
		t.Fatalf("list output:\n%s", out)
	}
}

func TestSecretsMoveReviewGetShowsTheMove(t *testing.T) {
	f, _ := moveReviewServer(t, true)
	code, out, errOut := run(t, f, goodKey, "secrets", "move-review", "get", "DB_PASSWORD")
	if code != 0 || !strings.Contains(out, "prod") || !strings.Contains(out, "dev") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	f, _ = moveReviewServer(t, false)
	if code, out, errOut := run(t, f, goodKey, "secrets", "review", "get", "DB_PASSWORD"); code != 0 || !strings.Contains(out+errOut, "no open move review") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestSecretsMoveReviewDoneClearsExactlyThatMove(t *testing.T) {
	f, seen := moveReviewServer(t, true)
	code, _, errOut := run(t, f, goodKey, "secrets", "move-review", "done", "DB_PASSWORD")
	if code != 0 {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	joined := strings.Join(*seen, "\n")
	if !strings.Contains(joined, "DELETE /api/secrets/sec1/move-review?movedAt=2026-12-19T10%3A00%3A00Z") {
		t.Fatalf("requests:\n%s", joined)
	}
}

func TestSecretsMoveReviewDoneWithNothingOpenExitsNotFound(t *testing.T) {
	f, seen := moveReviewServer(t, false)
	code, _, errOut := run(t, f, goodKey, "secrets", "move-review", "done", "DB_PASSWORD")
	if code != ExitNotFound || !strings.Contains(errOut, "no open move review") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	for _, s := range *seen {
		if strings.HasPrefix(s, "DELETE") {
			t.Fatalf("a clear was sent with nothing open: %v", *seen)
		}
	}
}

func TestSecretsMoveReviewDoneForbiddenNamesTheKey(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/secrets": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []map[string]any{{"id": "sec1", "name": "DB_PASSWORD", "scope": "global"}}, "total": 1})
		},
		"GET /api/secrets/sec1/move-review": func(w http.ResponseWriter, _ string) { ok(w, openMoveReview) },
	})
	code, _, errOut := run(t, f, goodKey, "secrets", "move-review", "done", "DB_PASSWORD")
	if code != ExitForbidden || !strings.Contains(errOut, "secrets.manage") {
		t.Fatalf("exit %d err %q; want forbidden naming secrets.manage", code, errOut)
	}
}
