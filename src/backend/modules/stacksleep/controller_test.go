// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

type fakeStacks struct{ info *stacksc.StackInfo }

func (f *fakeStacks) Describe(context.Context, string) (*stacksc.StackInfo, error) {
	return f.info, nil
}

// fakeSleeper is the stacks contract. A wake blocks on gate when one is set, so a test can hold the
// stack in its starting state while requests arrive.
type fakeSleeper struct {
	mu       sync.Mutex
	running  int
	sleeps   int
	wakes    int
	sleepErr error
	wakeErrs []error
	gate     chan struct{}
	// notReady is how many readiness checks still answer false; readyChecks counts them.
	notReady    int
	readyChecks int
}

func (f *fakeSleeper) Sleep(_ context.Context, _ stacksc.PowerRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sleepErr != nil {
		return f.sleepErr
	}
	f.sleeps++
	f.running = 0
	return nil
}

func (f *fakeSleeper) Wake(ctx context.Context, _ stacksc.PowerRequest) error {
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wakes++
	if len(f.wakeErrs) > 0 {
		err := f.wakeErrs[0]
		f.wakeErrs = f.wakeErrs[1:]
		if err != nil {
			return err
		}
	}
	f.running = 2
	return nil
}

func (f *fakeSleeper) Running(context.Context, string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running, nil
}

// Ready answers false for the first notReady calls after a wake, as a stack whose healthcheck is starting.
func (f *fakeSleeper) Ready(context.Context, string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readyChecks++
	if f.notReady > 0 {
		f.notReady--
		return false, nil
	}
	return f.running > 0, nil
}

func (f *fakeSleeper) counts() (sleeps, wakes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sleeps, f.wakes
}

type parkCall struct{ user, env, project, wakeURL, token string }

type fakeIngress struct {
	mu         sync.Mutex
	available  bool
	hosts      []HostMetric
	hostsErr   error
	parks      []parkCall
	releases   []string
	parkErr    error
	members    []WakeEndpoint
	membersErr error
	// probeDown is how many probes still find a target that does not answer.
	probeDown   int
	probes      int
	unsupported bool
}

func (f *fakeIngress) Probe(context.Context, string, string, string) (bool, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probes++
	if f.probeDown > 0 {
		f.probeDown--
		return false, f.unsupported, nil
	}
	return true, f.unsupported, nil
}

func (f *fakeIngress) WakeMembers(context.Context, string, string) ([]WakeEndpoint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.members), f.membersErr
}

func (f *fakeIngress) Available() bool { return f.available }

func (f *fakeIngress) Hosts(context.Context, string, string) ([]HostMetric, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.hosts), f.hostsErr
}

func (f *fakeIngress) Park(_ context.Context, user, env, project, wakeURL, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.parkErr != nil {
		return f.parkErr
	}
	f.parks = append(f.parks, parkCall{user, env, project, wakeURL, token})
	return nil
}

func (f *fakeIngress) Release(_ context.Context, _, _, project string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.releases = append(f.releases, project)
	return nil
}

func (f *fakeIngress) setRequests(n float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hosts = []HostMetric{{Host: "shop.example.com", Requests: n, Projects: []string{"shop"}}, {Host: "blog.example.com", Requests: 999, Projects: []string{"blog"}}}
}

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (f *fakeAudit) LogWithUser(_ *http.Request, _, _ string, e audit.Entry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, e)
}

func (f *fakeAudit) actions() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, e := range f.entries {
		out = append(out, e.Action)
	}
	return out
}

type rig struct {
	st      *store
	stacks  *fakeStacks
	sleeper *fakeSleeper
	ingress *fakeIngress
	audit   *fakeAudit
	clock   time.Time
	clockMu sync.Mutex
	ctrl    *Controller
	svc     *Service
	guard   *WakeGuard
	local   []string
}

// localIPs is the rig's stand-in for this process's interface addresses.
func (g *rig) localIPs() []string {
	g.clockMu.Lock()
	defer g.clockMu.Unlock()
	return slices.Clone(g.local)
}

func (g *rig) setLocal(ips ...string) {
	g.clockMu.Lock()
	g.local = ips
	g.clockMu.Unlock()
}

func (g *rig) now() time.Time {
	g.clockMu.Lock()
	defer g.clockMu.Unlock()
	return g.clock
}

func (g *rig) advance(d time.Duration) {
	g.clockMu.Lock()
	g.clock = g.clock.Add(d)
	g.clockMu.Unlock()
}

func newRig(t *testing.T) *rig {
	t.Helper()
	db, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("closing db: %v", err)
		}
	})
	ddl, err := migrationFiles.ReadFile("migrations/001_stack_sleep_policies.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	prevPoll := readyPoll
	readyPoll = 5 * time.Millisecond
	t.Cleanup(func() { readyPoll = prevPoll })
	g := &rig{
		st:      &store{db: db},
		stacks:  &fakeStacks{info: &stacksc.StackInfo{ID: "s1", Name: "shop", EnvironmentID: "env1", Services: []stacksc.ScaleService{{Name: "web"}}}},
		sleeper: &fakeSleeper{running: 2},
		ingress: &fakeIngress{available: true},
		audit:   &fakeAudit{},
		clock:   time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
	}
	g.ingress.setRequests(100)
	g.guard = NewWakeGuard()
	g.ctrl = NewController(Deps{Store: g.st, Stacks: g.stacks, Sleeper: g.sleeper, Ingress: g.ingress, Audit: g.audit,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Leader: func() bool { return true }, Now: g.now,
		Guard: g.guard, SelfIDs: func() []string { return []string{"selfcontainer"} }, LocalIPs: g.localIPs})
	g.svc = NewService(g.st, g.stacks, g.ingress, g.ctrl, "")
	g.svc.now = g.now
	return g
}

func (g *rig) enable(t *testing.T, idle int) {
	t.Helper()
	if _, err := g.svc.Set(context.Background(), "u1", Policy{StackName: "shop", Enabled: true, IdleMinutes: idle, WakeURL: "http://mcharbor:8705"}); err != nil {
		t.Fatalf("enable: %v", err)
	}
}

func (g *rig) rec(t *testing.T) Record {
	t.Helper()
	r, err := g.st.get(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (g *rig) tick() { g.ctrl.Tick(context.Background()) }

// asleep enables a 15-minute policy and lets the stack go idle long enough to sleep; it returns the token
// the routes were parked with.
func (g *rig) asleep(t *testing.T) string {
	t.Helper()
	g.enable(t, 15)
	g.tick()
	g.advance(16 * time.Minute)
	g.tick()
	if len(g.ingress.parks) != 1 {
		t.Fatalf("the idle stack was not parked: %+v", g.ingress.parks)
	}
	return g.ingress.parks[0].token
}

func TestAnIdleStackIsPutToSleepOnceTheIdleTimeHasPassed(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	g.tick() // baseline
	g.advance(10 * time.Minute)
	g.tick()
	if s, _ := g.sleeper.counts(); s != 0 {
		t.Fatal("the stack slept before its idle time")
	}
	g.advance(6 * time.Minute)
	g.tick()
	if s, _ := g.sleeper.counts(); s != 1 {
		t.Fatalf("sleeps = %d, want 1", s)
	}
	park := g.ingress.parks[0]
	if park.project != "shop" || park.env != "env1" || park.user != "u1" || park.wakeURL != "http://mcharbor:8705"+WakePath || !tokenRe.MatchString(park.token) {
		t.Fatalf("park = %+v", park)
	}
	rec := g.rec(t)
	if rec.State != StateAsleep || rec.tokenHash != hashToken(park.token) || rec.SleptAt == "" {
		t.Fatalf("record after sleep = %+v", rec)
	}
	if !slices.Contains(g.audit.actions(), "stack.sleep") {
		t.Fatalf("audit = %v, want stack.sleep", g.audit.actions())
	}
}

func TestRequestsKeepAStackAwake(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	for i := 0; i < 6; i++ {
		g.ingress.setRequests(float64(100 + i))
		g.tick()
		g.advance(5 * time.Minute)
	}
	if s, _ := g.sleeper.counts(); s != 0 || len(g.ingress.parks) != 0 {
		t.Fatalf("a stack with requests every 5 minutes was put to sleep (%d)", s)
	}
}

func TestAProxyRestartIsANewBaselineNotARequest(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	g.tick()
	g.advance(10 * time.Minute)
	g.ingress.setRequests(3) // the counter went down: the proxy restarted
	g.tick()
	g.advance(6 * time.Minute)
	g.tick()
	if s, _ := g.sleeper.counts(); s != 1 {
		t.Fatalf("sleeps = %d; a counter reset must not count as a request", s)
	}
}

func TestABusyDeployIsRespectedAndTheRoutesGoBack(t *testing.T) {
	g := newRig(t)
	g.sleeper.sleepErr = stacksc.ErrScaleBusy
	g.enable(t, 15)
	g.tick()
	g.advance(16 * time.Minute)
	g.tick()
	if len(g.ingress.parks) != 1 || !slices.Contains(g.ingress.releases, "shop") {
		t.Fatalf("parks %v, releases %v: a refused sleep must give the routes back", g.ingress.parks, g.ingress.releases)
	}
	rec := g.rec(t)
	if rec.State != StateAwake || rec.tokenHash != "" || rec.LastError != noteBusy {
		t.Fatalf("record = %+v", rec)
	}
	// The next tick tries again once the deploy is over.
	g.sleeper.sleepErr = nil
	g.tick()
	if s, _ := g.sleeper.counts(); s != 1 {
		t.Fatalf("sleeps = %d after the deploy finished, want 1", s)
	}
}

func TestMcHarborsOwnStackIsNeverPutToSleep(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	g.stacks.info = &stacksc.StackInfo{ID: "s1", Name: "shop", EnvironmentID: "env1", Services: []stacksc.ScaleService{{Name: "web", Refusal: stacksc.RefusalSelf}}}
	g.tick()
	g.advance(time.Hour)
	g.tick()
	if s, _ := g.sleeper.counts(); s != 0 || len(g.ingress.parks) != 0 {
		t.Fatal("McHarbor's own stack was put to sleep")
	}
	if g.rec(t).LastError != noteSelf {
		t.Fatalf("note = %q", g.rec(t).LastError)
	}
	if _, err := g.svc.Set(context.Background(), "u1", Policy{StackName: "shop", Enabled: true, IdleMinutes: 5, WakeURL: "http://mcharbor:8705"}); !errors.Is(err, ErrSelfStack) {
		t.Fatalf("enabling on McHarbor's own stack: err = %v, want ErrSelfStack", err)
	}
}

func TestAStackNoRouteFrontsIsNeverPutToSleep(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	g.ingress.hosts = []HostMetric{{Host: "blog.example.com", Requests: 1, Projects: []string{"blog"}}}
	g.tick()
	g.advance(time.Hour)
	g.tick()
	if s, _ := g.sleeper.counts(); s != 0 {
		t.Fatal("a stack with no route was put to sleep, which nothing could wake")
	}
	if g.rec(t).LastError != noteNoRoute {
		t.Fatalf("note = %q", g.rec(t).LastError)
	}
}

func TestAStackSomeoneStartedIsAwakeAgain(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	g.sleeper.mu.Lock()
	g.sleeper.running = 1 // an operator started it, or a deploy ran
	g.sleeper.mu.Unlock()
	g.tick()
	rec := g.rec(t)
	if rec.State != StateAwake || rec.tokenHash != "" || !slices.Contains(g.ingress.releases, "shop") {
		t.Fatalf("record %+v, releases %v", rec, g.ingress.releases)
	}
}

func TestConcurrentWakesStartTheStackOnce(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	g.sleeper.gate = make(chan struct{})
	calls := make([]*WakeCall, 20)
	for i := range calls {
		calls[i] = g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	}
	close(g.sleeper.gate)
	for _, c := range calls {
		<-c.Done()
		if c.Err() != nil {
			t.Fatalf("wake: %v", c.Err())
		}
	}
	if _, w := g.sleeper.counts(); w != 1 {
		t.Fatalf("wakes = %d, want 1", w)
	}
	rec := g.rec(t)
	if rec.State != StateAwake || rec.tokenHash != "" || rec.WokeAt == "" {
		t.Fatalf("record after wake = %+v", rec)
	}
	if !slices.Contains(g.audit.actions(), "stack.wake") {
		t.Fatalf("audit = %v, want stack.wake", g.audit.actions())
	}
}

func TestAWakeWaitsOutARunningDeploy(t *testing.T) {
	prev := busyRetry
	busyRetry = 10 * time.Millisecond
	t.Cleanup(func() { busyRetry = prev })
	g := newRig(t)
	g.asleep(t)
	g.sleeper.wakeErrs = []error{stacksc.ErrScaleBusy, stacksc.ErrScaleBusy, nil}
	c := g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	<-c.Done()
	if c.Err() != nil {
		t.Fatalf("wake: %v", c.Err())
	}
	if _, w := g.sleeper.counts(); w != 3 {
		t.Fatalf("wakes = %d, want three tries", w)
	}
}

func TestAFailedWakeLeavesTheStackAsleepAndParked(t *testing.T) {
	g := newRig(t)
	token := g.asleep(t)
	g.sleeper.wakeErrs = []error{errors.New("compose start failed")}
	c := g.ctrl.Wake(context.Background(), "shop", "", actorSleep, "trigger=test")
	<-c.Done()
	if c.Err() == nil {
		t.Fatal("a failed start reported success")
	}
	rec := g.rec(t)
	if rec.State != StateAsleep || rec.tokenHash != hashToken(token) || slices.Contains(g.ingress.releases, "shop") {
		t.Fatalf("record %+v, releases %v: the next request must still be able to wake it", rec, g.ingress.releases)
	}
}

func TestTurningOffASleepingStacksPolicyWakesItFirst(t *testing.T) {
	g := newRig(t)
	g.asleep(t)
	if _, err := g.svc.Set(context.Background(), "u1", Policy{StackName: "shop", Enabled: false, IdleMinutes: 15, WakeURL: "http://mcharbor:8705"}); err != nil {
		t.Fatal(err)
	}
	rec := g.rec(t)
	if rec.Enabled || rec.State != StateAwake || rec.tokenHash != "" {
		t.Fatalf("record = %+v", rec)
	}
	if _, w := g.sleeper.counts(); w != 1 {
		t.Fatalf("wakes = %d, want 1", w)
	}
}

func TestWakeNowWakesASleepingStackAndLeavesAnAwakeOneAlone(t *testing.T) {
	g := newRig(t)
	g.enable(t, 15)
	if _, err := g.svc.WakeNow(context.Background(), "u1", "op", "shop"); err != nil {
		t.Fatal(err)
	}
	if _, w := g.sleeper.counts(); w != 0 {
		t.Fatal("an awake stack was started")
	}
	g.tick()
	g.advance(16 * time.Minute)
	g.tick()
	env, err := g.svc.WakeNow(context.Background(), "u1", "op", "shop")
	if err != nil {
		t.Fatal(err)
	}
	if _, w := g.sleeper.counts(); w != 1 || g.rec(t).State != StateAwake || env != "env1" {
		t.Fatalf("WakeNow did not wake the sleeping stack, or lost its environment (%q)", env)
	}
	if _, err := g.svc.WakeNow(context.Background(), "u1", "op", "ghost"); !errors.Is(err, ErrStackUnknown) {
		t.Fatalf("unknown stack: err = %v", err)
	}
}

func TestEnablingIsRefusedWithoutAnIngressThatCanParkOrARoute(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	p := Policy{StackName: "shop", Enabled: true, IdleMinutes: 15, WakeURL: "http://mcharbor:8705"}
	g.ingress.available = false
	if _, err := g.svc.Set(ctx, "u1", p); !errors.Is(err, ErrNoIngress) {
		t.Fatalf("no ingress: err = %v", err)
	}
	g.ingress.available = true
	g.ingress.hosts = []HostMetric{{Host: "blog.example.com", Projects: []string{"blog"}}}
	if _, err := g.svc.Set(ctx, "u1", p); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("no route: err = %v", err)
	}
	g.ingress.setRequests(1)
	p.WakeURL = ""
	if _, err := g.svc.Set(ctx, "u1", p); !errors.Is(err, ErrWakeURLInvalid) {
		t.Fatalf("no wake address: err = %v", err)
	}
	for _, bad := range []Policy{{IdleMinutes: 0}, {IdleMinutes: MaxIdleMinutes + 1}, {IdleMinutes: 5, HoldSeconds: 2}, {IdleMinutes: 5, HoldSeconds: 301}} {
		bad.StackName, bad.WakeURL = "shop", "http://mcharbor:8705"
		if _, err := g.svc.Set(ctx, "u1", bad); !errors.Is(err, ErrPolicyInvalid) {
			t.Errorf("%+v: err = %v", bad, err)
		}
	}
	// Turning a policy off is always allowed.
	g.ingress.available = false
	if _, err := g.svc.Set(ctx, "u1", Policy{StackName: "shop", IdleMinutes: 15}); err != nil {
		t.Fatalf("saving a disabled policy: %v", err)
	}
}

func TestWakeURLMustBeAPlainBase(t *testing.T) {
	good := []struct{ in, want string }{
		{"http://mcharbor:8705", "http://mcharbor:8705"},
		{"https://harbor.lan/", "https://harbor.lan"},
		{" http://10.0.0.5:8705 ", "http://10.0.0.5:8705"},
	}
	for _, c := range good {
		got, err := NormalizeWakeURL(c.in)
		if err != nil || got != c.want {
			t.Errorf("NormalizeWakeURL(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "mcharbor:8705", "ftp://mcharbor", "http://mcharbor:8705/api", "http://u:p@mcharbor", "http://mcharbor?x=1",
		"http://mcharbor#a", "http://mcharbor:0", "http://mcharbor:70000", "http://{x}", "http://mc harbor", "http://mcharbor\n}"} {
		if _, err := NormalizeWakeURL(bad); !errors.Is(err, ErrWakeURLInvalid) {
			t.Errorf("NormalizeWakeURL(%q) accepted", bad)
		}
	}
}
