// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAWakeIsReportedOnlyOnceTheStackIsHealthyAndItsTargetsAnswer(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	g.sleeper.notReady = 3 // healthcheck still starting for three checks
	g.ingress.probeDown = 2
	c := g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	<-c.Done()
	if c.Err() != nil {
		t.Fatalf("wake: %v", c.Err())
	}
	g.sleeper.mu.Lock()
	checks := g.sleeper.readyChecks
	g.sleeper.mu.Unlock()
	if checks < 4 || g.ingress.probes < 3 {
		t.Fatalf("readiness checks %d, probes %d: the wake was reported before the stack was ready", checks, g.ingress.probes)
	}
	if rec := g.rec(t); rec.State != StateAwake || rec.tokenHash != "" || rec.LastError != "" {
		t.Fatalf("record after a ready wake = %+v", rec)
	}
}

func TestAHeldRequestWaitsForReadinessNotJustTheStart(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	g.setHold(t, 1)
	g.sleeper.notReady = 1 << 20 // never healthy within the hold
	prev := readyTimeout
	readyTimeout = 30 * time.Second
	t.Cleanup(func() { readyTimeout = prev })
	rec := httptest.NewRecorder()
	g.wakeHandler().HandleWake(rec, wakeRequest(token, "application/json"))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d: a request was passed to a stack that was started but not ready", rec.Code)
	}
	page := httptest.NewRecorder()
	g.wakeHandler().HandleWake(page, wakeRequest(token, "text/html"))
	if page.Code != http.StatusServiceUnavailable || !strings.Contains(page.Body.String(), "Starting shop") {
		t.Fatalf("a browser stopped seeing the starting page before the stack was ready: %d", page.Code)
	}
	// Let the stack become ready so the wake ends inside the test.
	g.sleeper.mu.Lock()
	g.sleeper.notReady = 0
	g.sleeper.mu.Unlock()
	deadline := time.Now().Add(5 * time.Second)
	for g.ctrl.inFlight("shop") != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if g.rec(t).State != StateAwake {
		t.Fatal("the wake did not finish once the stack was ready")
	}
}

func TestAStackThatNeverGetsReadyGetsItsRoutesBackAfterTheTimeout(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	prev := readyTimeout
	readyTimeout = 50 * time.Millisecond
	t.Cleanup(func() { readyTimeout = prev })
	g.sleeper.notReady = 1 << 20
	c := g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	<-c.Done()
	rec := g.rec(t)
	if rec.State != StateAwake || rec.tokenHash != "" || rec.LastError != noteNotReady || !slices.Contains(g.ingress.releases, "shop") {
		t.Fatalf("record %+v, releases %v", rec, g.ingress.releases)
	}
}

func TestTheInFlightCallAloneDedupesConcurrentWakes(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	// With the per-stack lock bypassed, only the in-flight call stands between twenty callers and twenty starts.
	g.ctrl.lockStack = func(string) func() { return func() {} }
	g.sleeper.gate = make(chan struct{})
	calls := make([]*WakeCall, 20)
	for i := range calls {
		calls[i] = g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	}
	close(g.sleeper.gate)
	for _, c := range calls {
		<-c.Done()
	}
	if _, w := g.sleeper.counts(); w != 1 {
		t.Fatalf("starts = %d with the lock bypassed, want 1", w)
	}
}

func TestHeldRequestsAreCappedAcrossStacks(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	g.sleeper.gate = make(chan struct{})
	defer close(g.sleeper.gate)
	h := g.wakeHandler()
	h.maxHeld = 1
	first := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.HandleWake(rec, wakeRequest(token, "application/json"))
		first <- rec.Code
	}()
	deadline := time.Now().Add(2 * time.Second)
	for h.held.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	start := time.Now()
	rec := httptest.NewRecorder()
	h.HandleWake(rec, wakeRequest(token, "application/json"))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("over the cap: status %d after %s, want an immediate 503", rec.Code, time.Since(start))
	}
}

func TestAPublicWakeIsAuditedWithTheClientAddress(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	req := wakeRequest(token, "application/json")
	req.Header.Set("X-Test-Client", "203.0.113.7")
	req.Header.Set("X-Forwarded-For", "198.51.100.4, 10.0.0.1")
	g.wakeHandler().HandleWake(httptest.NewRecorder(), req)
	if d := wakeDetail(wakeRequestWithXFF("evil\nline"), "p"); strings.Contains(d, "evil") {
		t.Fatalf("a forged forwarded address reached the audit detail: %q", d)
	}
	g.audit.mu.Lock()
	defer g.audit.mu.Unlock()
	for _, e := range g.audit.entries {
		if e.Action == "stack.wake" {
			if !strings.Contains(e.Details, "client=203.0.113.7") || !strings.Contains(e.Details, "claimedClientIp=198.51.100.4") || e.EnvironmentID != "env1" {
				t.Fatalf("wake audit = %+v", e)
			}
			return
		}
	}
	t.Fatal("no stack.wake audit entry")
}

func TestAFailedWakeIsRedactedBeforeItIsStored(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	g.sleeper.wakeErrs = []error{errors.New("compose start failed: cannot reach unix:///var/run/docker.sock")}
	c := g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	<-c.Done()
	if c.Err() == nil || strings.Contains(c.Err().Error(), "docker.sock") {
		t.Fatalf("returned error %v carries the socket path", c.Err())
	}
	if rec := g.rec(t); strings.Contains(rec.LastError, "docker.sock") || !strings.Contains(rec.LastError, "[socket]") {
		t.Fatalf("stored error %q was not redacted", rec.LastError)
	}
}

func wakeRequestWithXFF(xff string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, WakePath, nil)
	r.Header.Set("X-Forwarded-For", xff)
	return r
}

// localAddrRequest is a request as the server sees it when it arrived on local address ip.
func localAddrRequest(path, ip string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	addr := &net.TCPAddr{IP: net.ParseIP(ip), Port: 8705}
	return r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, addr))
}

func TestOnlyTheWakeRouteAnswersOnMcHarborsWakeNetworkAddress(t *testing.T) {
	g := newRig(t)
	g.setLocal("10.0.0.5", "172.30.0.3", "172.31.0.9")
	g.ingress.members = []WakeEndpoint{{ContainerID: "selfcontainer-full-id", IP: "172.30.0.3"}, {ContainerID: "someoneelse", IP: "172.31.0.9"}}
	g.asleep(t)
	served := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { served++ })
	mw := g.guard.Middleware(next)
	for path, want := range map[string]int{"/api/stacks": http.StatusNotFound, "/api/auth/login": http.StatusNotFound, WakePath: http.StatusOK} {
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, localAddrRequest(path, "172.30.0.3"))
		if rec.Code != want {
			t.Errorf("%s on the wake address: %d, want %d", path, rec.Code, want)
		}
	}
	// Another environment's wake host is not McHarbor, and McHarbor's other addresses stay open.
	for _, ip := range []string{"172.31.0.9", "10.0.0.5"} {
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, localAddrRequest("/api/stacks", ip))
		if rec.Code != http.StatusOK {
			t.Errorf("/api/stacks on %s: %d, want it served", ip, rec.Code)
		}
	}
	if served != 3 {
		t.Fatalf("served %d requests, want 3", served)
	}
}

func armedSet(g *rig) []string {
	a := g.guard.Armed()
	slices.Sort(a)
	return a
}

func TestAStaleAddressOnAReusedSubnetIsNeverArmed(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	// McHarbor once sat on the wake network at 172.30.0.3. The network is gone, and Docker gave the same
	// subnet to another of McHarbor's own networks: the address is McHarbor's main one now.
	g.setLocal("172.30.0.3")
	g.ingress.members = []WakeEndpoint{}
	g.ctrl.RefreshGuard(context.Background())
	if a := armedSet(g); len(a) != 0 {
		t.Fatalf("armed %v with nothing on the wake network", a)
	}
	// Someone else holds that address on the wake network of another environment.
	g.ingress.members = []WakeEndpoint{{ContainerID: "another-container", IP: "172.30.0.3"}}
	g.ctrl.RefreshGuard(context.Background())
	if a := armedSet(g); len(a) != 0 {
		t.Fatalf("armed %v for a container that is not McHarbor", a)
	}
	rec := httptest.NewRecorder()
	g.guard.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, localAddrRequest("/api/stacks", "172.30.0.3"))
	if rec.Code != http.StatusOK {
		t.Fatalf("McHarbor's own address answered %d", rec.Code)
	}
}

func TestARecreatedWakeNetworkReArmsWithTheNewAddressOnly(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	ctx := context.Background()
	g.setLocal("10.0.0.5", "172.30.0.3")
	g.ingress.members = []WakeEndpoint{{ContainerID: "selfcontainer", IP: "172.30.0.3"}}
	g.ctrl.RefreshGuard(ctx)
	if a := armedSet(g); !slices.Equal(a, []string{"172.30.0.3"}) {
		t.Fatalf("armed %v, want the wake address", a)
	}
	// The network was recreated: McHarbor is on it at a new address, and the old one is gone from it.
	g.setLocal("10.0.0.5", "172.33.0.4")
	g.ingress.members = []WakeEndpoint{{ContainerID: "selfcontainer", IP: "172.33.0.4"}}
	g.ctrl.RefreshGuard(ctx)
	if a := armedSet(g); !slices.Equal(a, []string{"172.33.0.4"}) {
		t.Fatalf("armed %v after the recreate, want only the new address", a)
	}
	// An environment that cannot be asked keeps only addresses this process still has.
	g.ingress.membersErr = errors.New("plugin unavailable")
	g.setLocal("10.0.0.5")
	g.ctrl.RefreshGuard(ctx)
	if a := armedSet(g); len(a) != 0 {
		t.Fatalf("armed %v though the address left this process", a)
	}
}

// TestAnUnloadedIngressPluginKeepsOnlyAddressesThisProcessStillHolds: with the plugin gone nothing can
// be asked, so the guard keeps what is still McHarbor's own address and drops the rest.
func TestAnUnloadedIngressPluginKeepsOnlyAddressesThisProcessStillHolds(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	ctx := context.Background()
	g.setLocal("10.0.0.5", "172.30.0.3", "172.31.0.9")
	g.ingress.members = []WakeEndpoint{{ContainerID: "selfcontainer", IP: "172.30.0.3"}}
	g.ctrl.RefreshGuard(ctx)
	if a := armedSet(g); !slices.Equal(a, []string{"172.30.0.3"}) {
		t.Fatalf("armed %v, want the wake address", a)
	}
	g.ingress.available = false
	g.ctrl.RefreshGuard(ctx)
	if a := armedSet(g); !slices.Equal(a, []string{"172.30.0.3"}) {
		t.Fatalf("armed %v with the plugin unloaded, want the still-local address kept", a)
	}
	g.setLocal("10.0.0.5")
	g.ctrl.RefreshGuard(ctx)
	if a := armedSet(g); len(a) != 0 {
		t.Fatalf("armed %v though the address left this process", a)
	}
}

func TestSelfContainerMatchingUsesTheFullOrShortID(t *testing.T) {
	full := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for id, want := range map[string]bool{full: true, "0123456789ab": true, "": false, "fedcba987654": false} {
		if got := matchesSelf(full, []string{id}); got != want {
			t.Errorf("matchesSelf(%q) = %v, want %v", id, got, want)
		}
	}
	if matchesSelf("", []string{full}) {
		t.Error("an empty member id matched")
	}
}

func TestEnablingIsRefusedForAStackOnTheWakeNetwork(t *testing.T) {
	g := newRig(t)
	g.ingress.members = []WakeEndpoint{{ContainerID: "c9", IP: "172.30.0.9", Name: "shop-web-1", Project: "shop"}}
	_, err := g.svc.Set(context.Background(), "u1", Policy{StackName: "shop", Enabled: true, IdleMinutes: 15, WakeURL: "http://mcharbor:8705"})
	if !errors.Is(err, ErrWakeNetworkJoined) {
		t.Fatalf("err = %v, want ErrWakeNetworkJoined", err)
	}
}

func TestAProxyThatCannotProbeFallsBackToHealthchecksAndLogsOnce(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	g.ingress.unsupported = true
	c := g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	<-c.Done()
	if c.Err() != nil || g.rec(t).State != StateAwake {
		t.Fatalf("wake: %v", c.Err())
	}
	if _, logged := g.ctrl.probeFallback.Load("shop"); !logged {
		t.Fatal("the fallback to healthchecks was not recorded")
	}
}
