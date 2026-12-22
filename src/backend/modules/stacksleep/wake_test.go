// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func (g *rig) wakeHandler() *WakeHandler {
	return NewWakeHandler(g.st, g.ctrl, func(r *http.Request) string { return r.Header.Get("X-Test-Client") })
}

func wakeRequest(token, accept string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, WakePath, nil)
	if token != "" {
		r.Header.Set(WakeHeader, token)
	}
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	return r
}

// setHold shortens the stored hold time below what the API accepts, so a timeout test is quick.
func (g *rig) setHold(t *testing.T, seconds int) {
	t.Helper()
	if _, err := g.st.db.Exec(`UPDATE stack_sleep_policies SET hold_seconds = ? WHERE stack_name = 'shop'`, seconds); err != nil {
		t.Fatal(err)
	}
}

func TestABrowserGetsTheStartingPageWhileTheStackStarts(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	g.sleeper.gate = make(chan struct{})
	defer close(g.sleeper.gate)
	rec := httptest.NewRecorder()
	req := wakeRequest(token, "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "nl")
	g.wakeHandler().HandleWake(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusServiceUnavailable || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("status %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("headers = %v", rec.Header())
	}
	for _, want := range []string{"shop wordt gestart", `http-equiv="refresh"`, `lang="nl"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q:\n%s", want, body)
		}
	}
}

func TestTheStartingPageEscapesTheStackName(t *testing.T) {
	page, err := renderPage("en", `<script>alert(1)</script>`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "<script>") {
		t.Fatalf("the stack name reached the page unescaped:\n%s", page)
	}
}

func TestAnAPIRequestIsHeldUntilTheStackIsUpThenPassedThrough(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	g.sleeper.gate = make(chan struct{})
	go func() {
		time.Sleep(100 * time.Millisecond)
		close(g.sleeper.gate)
	}()
	rec := httptest.NewRecorder()
	g.wakeHandler().HandleWake(rec, wakeRequest(token, "application/json"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204 so the proxy passes the request on: %s", rec.Code, rec.Body.String())
	}
	if r := g.rec(t); r.State != StateAwake || r.tokenHash != "" {
		t.Fatalf("record after the held request = %+v", r)
	}
}

func TestAnAPIRequestGets503WithRetryAfterWhenTheHoldRunsOut(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	g.setHold(t, 1)
	g.sleeper.gate = make(chan struct{})
	defer close(g.sleeper.gate)
	rec := httptest.NewRecorder()
	start := time.Now()
	g.wakeHandler().HandleWake(rec, wakeRequest(token, "application/json"))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d, headers %v", rec.Code, rec.Header())
	}
	if !strings.Contains(rec.Body.String(), string(ErrSleepStarting)) {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if time.Since(start) < time.Second {
		t.Fatal("the request was not held for its hold time")
	}
}

func TestConcurrentRequestsWakeTheStackOnce(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	g.sleeper.gate = make(chan struct{})
	h := g.wakeHandler()
	var wg sync.WaitGroup
	codes := make(chan int, 30)
	var sent sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		sent.Add(1)
		accept := "application/json"
		if i%3 == 0 {
			accept = "text/html"
		}
		go func() {
			defer wg.Done()
			rec, req := httptest.NewRecorder(), wakeRequest(token, accept)
			sent.Done()
			h.HandleWake(rec, req)
			codes <- rec.Code
		}()
	}
	// The token ends when the stack is awake, so a request that arrives after that is rightly a 404.
	sent.Wait()
	time.Sleep(500 * time.Millisecond)
	close(g.sleeper.gate)
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != http.StatusNoContent && c != http.StatusServiceUnavailable {
			t.Fatalf("unexpected status %d", c)
		}
	}
	if _, w := g.sleeper.counts(); w != 1 {
		t.Fatalf("the stack was started %d times, want once", w)
	}
}

func TestAnUnknownOrMalformedTokenGetsABare404AndIsRateLimited(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	h := g.wakeHandler()
	for _, token := range []string{"", "short", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "not a token at all, with spaces and {braces}"} {
		rec := httptest.NewRecorder()
		req := wakeRequest(token, "text/html")
		req.Header.Set("X-Test-Client", "visitor-"+token)
		h.HandleWake(rec, req)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "shop") {
			t.Fatalf("token %q: status %d body %q", token, rec.Code, rec.Body.String())
		}
	}
	if _, w := g.sleeper.counts(); w != 0 {
		t.Fatal("a request without the route's token woke the stack")
	}
	last := 0
	for i := 0; i < missesPerMinute+1; i++ {
		rec := httptest.NewRecorder()
		req := wakeRequest("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "")
		req.Header.Set("X-Test-Client", "scanner")
		h.HandleWake(rec, req)
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("the %dth miss got %d, want 429", missesPerMinute+1, last)
	}
}

func TestATokenStopsWorkingOnceTheStackIsAwake(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	c := g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	<-c.Done()
	rec := httptest.NewRecorder()
	g.wakeHandler().HandleWake(rec, wakeRequest(token, "application/json"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("a retired token got %d, want 404", rec.Code)
	}
	if _, w := g.sleeper.counts(); w != 1 {
		t.Fatalf("wakes = %d", w)
	}
}

func TestAnAwakeStackWhoseRoutesAreStillParkedPassesThrough(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	if err := g.st.setAwake(context.Background(), g.rec(t).ID, g.now()); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	g.wakeHandler().HandleWake(rec, wakeRequest(token, "text/html"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204 while the proxy still sends the old token", rec.Code)
	}
	if _, w := g.sleeper.counts(); w != 0 {
		t.Fatal("an awake stack was started again")
	}
}
