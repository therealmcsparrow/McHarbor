// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	metricsc "github.com/therealmcsparrow/mcharbor/core/contracts/metrics"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

type fakeScaler struct {
	info   *stacksc.StackInfo
	scales []stacksc.ScaleRequest
	err    error
	// hook, when set, answers each scale instead of err.
	hook func() error
}

func (f *fakeScaler) Describe(context.Context, string) (*stacksc.StackInfo, error) {
	return f.info, nil
}
func (f *fakeScaler) Scale(_ context.Context, r stacksc.ScaleRequest) error {
	f.scales = append(f.scales, r)
	if f.hook != nil {
		return f.hook()
	}
	return f.err
}

type fakeSampler struct {
	samples map[string]metricsc.ContainerSample
	since   []time.Time
}

func (f *fakeSampler) RecentContainerSamples(_ context.Context, _ string, _ []string, since time.Time) (map[string]metricsc.ContainerSample, error) {
	f.since = append(f.since, since)
	return f.samples, nil
}

type fakeIngress struct {
	hosts    []HostMetric
	syncs    int
	alias    string
	metrics  int
	releases []string
	syncErr  error
	upgrade  bool
}

func (f *fakeIngress) ReleaseUpstream(_ context.Context, user, _, project, service string) error {
	f.releases = append(f.releases, user+":"+project+"/"+service)
	return nil
}

func (f *fakeIngress) HostMetrics(context.Context, string, string) (IngressMetrics, error) {
	f.metrics++
	return IngressMetrics{Hosts: f.hosts, UpgradeRequired: f.upgrade}, nil
}
func (f *fakeIngress) SyncUpstream(context.Context, string, string, string, string) (string, error) {
	f.syncs++
	return f.alias, f.syncErr
}

type fakeReplicas struct{ reps []Replica }

func (f *fakeReplicas) Running(context.Context, string, string, string) ([]Replica, error) {
	return f.reps, nil
}

type fakeAudit struct{ entries []audit.Entry }

func (f *fakeAudit) LogWithUser(_ *http.Request, _, _ string, e audit.Entry) {
	f.entries = append(f.entries, e)
}

type rig struct {
	st       *store
	scaler   *fakeScaler
	sampler  *fakeSampler
	ingress  *fakeIngress
	replicas *fakeReplicas
	audit    *fakeAudit
	leader   bool
	clock    time.Time
	engine   *Engine
}

func newRig(t *testing.T, replicas int) *rig {
	t.Helper()
	db, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("closing db: %v", err)
		}
	})
	applyMigration(t, db, "migrations/001_autoscale_policies.sql")
	g := &rig{
		st:       &store{db: db},
		scaler:   &fakeScaler{info: &stacksc.StackInfo{ID: "s1", Name: "shop", EnvironmentID: "env1", Services: []stacksc.ScaleService{{Name: "web"}, {Name: "api", Refusal: stacksc.RefusalContainerName}}}},
		sampler:  &fakeSampler{samples: map[string]metricsc.ContainerSample{}},
		ingress:  &fakeIngress{alias: "web.shop.svc"},
		replicas: &fakeReplicas{},
		audit:    &fakeAudit{},
		leader:   true,
		clock:    time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
	}
	g.setReplicas(replicas)
	g.engine = NewEngine(EngineDeps{Store: g.st, Scaler: g.scaler, Sampler: g.sampler, Ingress: g.ingress, Replicas: g.replicas, Audit: g.audit,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Leader: func() bool { return g.leader }, Now: func() time.Time { return g.clock }})
	return g
}

func applyMigration(t *testing.T, db *sql.DB, name string) {
	t.Helper()
	ddl, err := migrationFiles.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
}

func (g *rig) setReplicas(n int) {
	g.replicas.reps = nil
	g.sampler.samples = map[string]metricsc.ContainerSample{}
	for i := 0; i < n; i++ {
		id := string(rune('a' + i))
		g.replicas.reps = append(g.replicas.reps, Replica{ID: id, Name: "shop-web-" + id})
	}
}

// load gives every replica the same CPU and memory reading.
func (g *rig) load(cpu, memPct float64) {
	for _, r := range g.replicas.reps {
		g.sampler.samples[r.ID] = metricsc.ContainerSample{ContainerID: r.ID, CPUPercent: cpu, MemUsed: int64(memPct), MemLimit: 100, Samples: 3}
	}
}

func (g *rig) policy(t *testing.T, mutate func(*Policy)) {
	t.Helper()
	p := Policy{StackName: "shop", Service: "web", Enabled: true, MinReplicas: 1, MaxReplicas: 5, CPUTarget: 70, ScaleUpCooldownSec: 60, ScaleDownCooldownSec: 300}
	if mutate != nil {
		mutate(&p)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := g.st.upsert(context.Background(), p, "env1", "u1", g.clock); err != nil {
		t.Fatal(err)
	}
}

func (g *rig) tick() { g.engine.Tick(context.Background()) }

func TestOnlyTheLeaderScales(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(200, 10)
	g.leader = false
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("a follower scaled: %+v", g.scaler.scales)
	}
	g.leader = true
	g.tick()
	if len(g.scaler.scales) != 1 {
		t.Fatalf("the leader did not scale: %+v", g.scaler.scales)
	}
}

func TestScaleUpOnCPUIsRecordedAndAudited(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(140, 10) // 140 against 70 at 2 replicas asks for 4
	g.tick()
	if len(g.scaler.scales) != 1 {
		t.Fatalf("scales = %+v", g.scaler.scales)
	}
	s := g.scaler.scales[0]
	if s.Replicas != 4 || s.Service != "web" || s.StackName != "shop" || s.Actor != "autoscaler" || s.Reason == "" {
		t.Fatalf("scale request = %+v", s)
	}
	rec, err := g.st.get(context.Background(), "shop", "web")
	if err != nil || rec.LastScaledAt == "" || rec.LastDecision == "" {
		t.Fatalf("state not recorded: %+v, %v", rec, err)
	}
	if len(g.audit.entries) != 1 || g.audit.entries[0].Action != "stack.autoscale" || g.audit.entries[0].EntityName != "shop" {
		t.Fatalf("audit = %+v", g.audit.entries)
	}
}

func TestNeverScalesPastTheMaximum(t *testing.T) {
	g := newRig(t, 5)
	g.policy(t, nil)
	g.load(900, 10)
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("scaled past the maximum: %+v", g.scaler.scales)
	}
	g.setReplicas(3)
	g.load(900, 10)
	g.tick()
	if len(g.scaler.scales) != 1 || g.scaler.scales[0].Replicas != 5 {
		t.Fatalf("scales = %+v, want one scale capped at 5", g.scaler.scales)
	}
}

func TestNeverScalesBelowTheMinimumAndRespectsTheDownCooldown(t *testing.T) {
	g := newRig(t, 3)
	g.policy(t, func(p *Policy) { p.MinReplicas = 2 })
	g.load(1, 1)
	g.tick()
	if len(g.scaler.scales) != 1 || g.scaler.scales[0].Replicas != 2 {
		t.Fatalf("scales = %+v, want a scale down to the minimum 2", g.scaler.scales)
	}
	// Right after, still idle at the minimum: nothing more.
	g.setReplicas(2)
	g.load(1, 1)
	g.clock = g.clock.Add(time.Hour)
	g.tick()
	if len(g.scaler.scales) != 1 {
		t.Fatalf("scaled below the minimum: %+v", g.scaler.scales)
	}
}

func TestScaleDownWaitsForTheCooldown(t *testing.T) {
	g := newRig(t, 4)
	g.policy(t, func(p *Policy) { p.MinReplicas = 1 })
	g.load(5, 5)
	g.tick()
	if len(g.scaler.scales) != 1 {
		t.Fatalf("first scale: %+v", g.scaler.scales)
	}
	g.setReplicas(1)
	g.setReplicas(3)
	g.load(5, 5)
	g.clock = g.clock.Add(2 * time.Minute) // inside the 5 minute down cooldown
	g.tick()
	if len(g.scaler.scales) != 1 {
		t.Fatalf("scaled down inside the cooldown: %+v", g.scaler.scales)
	}
	g.clock = g.clock.Add(4 * time.Minute)
	g.tick()
	if len(g.scaler.scales) != 2 {
		t.Fatalf("did not scale down after the cooldown: %+v", g.scaler.scales)
	}
}

func TestScaleDownNeedsEverySignalBelowItsTarget(t *testing.T) {
	g := newRig(t, 4)
	g.policy(t, func(p *Policy) { p.MemoryTarget = 80 })
	g.load(5, 90) // CPU idle, memory over its target: no scale-down, and memory asks for a scale-up
	g.tick()
	for _, s := range g.scaler.scales {
		if s.Replicas < 4 {
			t.Fatalf("scaled down while memory was over its target: %+v", s)
		}
	}
	// A configured request-rate target with no ingress reading blocks the scale-down.
	g2 := newRig(t, 4)
	g2.policy(t, func(p *Policy) { p.RPSTarget = 50 })
	g2.load(5, 5)
	g2.ingress.hosts = nil
	g2.tick()
	if len(g2.scaler.scales) != 0 {
		t.Fatalf("scaled down with the request rate unknown: %+v", g2.scaler.scales)
	}
}

func TestServiceWithContainerNameIsRefusedNotScaled(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, func(p *Policy) { p.Service = "api" })
	g.load(500, 10)
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("scaled a service with container_name: %+v", g.scaler.scales)
	}
	rec, err := g.st.get(context.Background(), "shop", "api")
	if err != nil {
		t.Fatal(err)
	}
	if rec.LastDecision != "refused_container_name" {
		t.Fatalf("decision = %q", rec.LastDecision)
	}
}

func TestStoppedStackIsNeverStarted(t *testing.T) {
	g := newRig(t, 0)
	g.policy(t, func(p *Policy) { p.MinReplicas = 2 })
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("started a stopped stack: %+v", g.scaler.scales)
	}
}

func TestRequestRateScalesUpFromTheProxyCounters(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, func(p *Policy) { p.CPUTarget, p.RPSTarget = 0, 100 })
	g.ingress.hosts = []HostMetric{{Host: "shop.example.com", Requests: 1000, Targets: []string{"web.shop.svc"}}, {Host: "other.example.com", Requests: 9, Targets: []string{"other"}}}
	g.tick() // first reading: only a baseline
	if len(g.scaler.scales) != 0 {
		t.Fatalf("scaled on a single counter reading: %+v", g.scaler.scales)
	}
	g.clock = g.clock.Add(10 * time.Second)
	g.ingress.hosts[0].Requests = 3000 // 200 req/s over two replicas is 100 each
	g.ingress.hosts[1].Requests = 90000
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("100 req/s per replica is at the target, not over it: %+v", g.scaler.scales)
	}
	g.clock = g.clock.Add(10 * time.Second)
	g.ingress.hosts[0].Requests = 7000 // 400 req/s, 200 per replica
	g.tick()
	if len(g.scaler.scales) != 1 || g.scaler.scales[0].Replicas != 4 {
		t.Fatalf("scales = %+v, want one to 4", g.scaler.scales)
	}
}

func TestProxyRestartResetsTheRateBaseline(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, func(p *Policy) { p.CPUTarget, p.RPSTarget = 0, 100 })
	g.ingress.hosts = []HostMetric{{Host: "shop.example.com", Requests: 50000, Targets: []string{"web.shop.svc"}}}
	g.tick()
	g.clock = g.clock.Add(10 * time.Second)
	g.ingress.hosts[0].Requests = 10 // the counter went down: the proxy restarted
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("treated a counter reset as traffic: %+v", g.scaler.scales)
	}
}

func TestIngressIsSyncedWhenTheReplicaSetChanges(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(50, 10)
	g.tick()
	g.tick()
	if g.ingress.syncs != 1 {
		t.Fatalf("syncs = %d, want 1 for an unchanged replica set", g.ingress.syncs)
	}
	g.setReplicas(3)
	g.load(50, 10)
	g.tick()
	if g.ingress.syncs != 2 {
		t.Fatalf("syncs = %d, want 2 after the replica set changed", g.ingress.syncs)
	}
}

func TestDeployReRegistersTheReplicasAtOnce(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(50, 10)
	g.tick()
	if g.ingress.syncs != 1 {
		t.Fatalf("syncs = %d after the first tick", g.ingress.syncs)
	}
	// The deploy recreated the containers: same count, new ids. No tick runs before the event.
	g.replicas.reps = []Replica{{ID: "x", Name: "shop-web-x"}, {ID: "y", Name: "shop-web-y"}}
	g.engine.OnDeployed(context.Background(), stacksc.Deploy{StackName: "shop", EnvironmentID: "env1"})
	if g.ingress.syncs != 2 {
		t.Fatalf("syncs = %d, want the deployed event to re-register immediately", g.ingress.syncs)
	}
	// Even when the ids happen to be the same, a deploy re-registers: the networks were re-made.
	g.engine.OnDeployed(context.Background(), stacksc.Deploy{StackName: "shop", EnvironmentID: "env1"})
	if g.ingress.syncs != 3 {
		t.Fatalf("syncs = %d, want a re-registration on every deploy", g.ingress.syncs)
	}
}

func TestDeployOfAStackWithTheAutoscalerOffRegistersNothing(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, func(p *Policy) { p.Enabled = false })
	g.engine.OnDeployed(context.Background(), stacksc.Deploy{StackName: "shop", EnvironmentID: "env1"})
	g.engine.OnDeployed(context.Background(), stacksc.Deploy{StackName: "other", EnvironmentID: "env1"})
	if g.ingress.syncs != 0 {
		t.Fatalf("syncs = %d for a disabled policy and a stack with none", g.ingress.syncs)
	}
}

func TestDisablingOrRemovingAPolicyGivesTheRoutesBackAndForgets(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(50, 10)
	g.tick()
	svc := NewService(g.st, g.scaler, g.ingress, g.engine.Forget, nil)
	p := Policy{StackName: "shop", Service: "web", Enabled: false, MinReplicas: 1, MaxReplicas: 5, CPUTarget: 70}
	if _, err := svc.Set(context.Background(), "u9", p); err != nil {
		t.Fatal(err)
	}
	if len(g.ingress.releases) != 1 || g.ingress.releases[0] != "u9:shop/web" {
		t.Fatalf("releases = %v, want one for the disabled policy", g.ingress.releases)
	}
	// Turned on again with the very same replicas, the service is registered afresh.
	p.Enabled = true
	if _, err := svc.Set(context.Background(), "u9", p); err != nil {
		t.Fatal(err)
	}
	before := g.ingress.syncs
	g.tick()
	if g.ingress.syncs != before+1 {
		t.Fatalf("syncs %d -> %d: re-enabling must register again even though the replicas did not change", before, g.ingress.syncs)
	}
	if err := svc.Remove(context.Background(), "u9", "shop", "web"); err != nil {
		t.Fatal(err)
	}
	if len(g.ingress.releases) != 2 || g.ingress.releases[1] != "u9:shop/web" {
		t.Fatalf("releases = %v, want one more for the removed policy", g.ingress.releases)
	}
}

func TestScaleWaitsOutADeploy(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(200, 10)
	g.scaler.err = stacksc.ErrScaleBusy
	g.tick()
	rec, err := g.st.get(context.Background(), "shop", "web")
	if err != nil {
		t.Fatal(err)
	}
	if rec.LastScaledAt != "" || rec.LastDecision != "deploy_in_progress" || len(g.audit.entries) != 0 {
		t.Fatalf("a skipped scale left state: %+v, audit %v", rec, g.audit.entries)
	}
	// No cooldown was started, so the next tick scales as soon as the deploy is over.
	g.scaler.err = nil
	g.tick()
	if len(g.scaler.scales) != 2 || g.scaler.scales[1].Replicas != 5 {
		t.Fatalf("scales = %+v, want the retry to scale to 5", g.scaler.scales)
	}
}

func TestStackThatRunsMcHarborIsRefusedOnceAndNeverRetried(t *testing.T) {
	g := newRig(t, 2)
	g.scaler.info.Services = []stacksc.ScaleService{{Name: "web", Refusal: stacksc.RefusalSelf}}
	g.policy(t, nil)
	g.load(900, 10)
	g.tick()
	g.tick()
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("a scale was attempted against the stack that runs McHarbor: %+v", g.scaler.scales)
	}
	rec, err := g.st.get(context.Background(), "shop", "web")
	if err != nil || rec.LastDecision != "refused_self" {
		t.Fatalf("decision = %q, %v", rec.LastDecision, err)
	}
}

func TestSamplesFromBeforeTheLastScaleAreIgnored(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	scaledAt := g.clock.Add(-20 * time.Second)
	if err := g.st.setScaled(context.Background(), mustID(t, g), scaledAt, "up 1 -> 2"); err != nil {
		t.Fatal(err)
	}
	g.load(50, 10)
	g.tick()
	if len(g.sampler.since) == 0 || !g.sampler.since[0].Equal(scaledAt) {
		t.Fatalf("sample window starts at %v, want the last scale at %v, not 90 s back", g.sampler.since, scaledAt)
	}
	// Long after a scale the ordinary window applies.
	g.sampler.since = nil
	g.clock = g.clock.Add(time.Hour)
	g.tick()
	if want := g.clock.Add(-sampleWindow); len(g.sampler.since) == 0 || !g.sampler.since[0].Equal(want) {
		t.Fatalf("sample window starts at %v, want %v", g.sampler.since, want)
	}
}

func mustID(t *testing.T, g *rig) string {
	t.Helper()
	rec, err := g.st.get(context.Background(), "shop", "web")
	if err != nil {
		t.Fatal(err)
	}
	return rec.ID
}

func TestProxySyncFailureIsWarnedAndShownOnThePolicy(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(50, 10)
	g.ingress.syncErr = errors.New("the proxy rejected the configuration")
	g.tick()
	view, err := NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Services[0].IngressError; got != "the proxy rejected the configuration" {
		t.Fatalf("ingressError = %q", got)
	}
	// And it clears once the sync works.
	g.ingress.syncErr = nil
	g.tick()
	view, err = NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || view.Services[0].IngressError != "" {
		t.Fatalf("ingressError = %q, %v; want it cleared", view.Services[0].IngressError, err)
	}
}

func TestRequestRateTargetOnAnOldControllerAsksForAnUpgrade(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, func(p *Policy) { p.CPUTarget, p.RPSTarget = 0, 100 })
	g.ingress.upgrade = true
	g.tick()
	view, err := NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || view.Services[0].IngressNotice != NoticeControllerUpgrade {
		t.Fatalf("notice = %q, %v; want the controller-upgrade notice", view.Services[0].IngressNotice, err)
	}
	if len(g.scaler.scales) != 0 {
		t.Fatalf("scaled on a request rate that cannot be read: %+v", g.scaler.scales)
	}
	// Once the controller is upgraded the notice goes away.
	g.ingress.upgrade = false
	g.tick()
	view, err = NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || view.Services[0].IngressNotice != "" {
		t.Fatalf("notice = %q, %v; want it cleared", view.Services[0].IngressNotice, err)
	}
}

func TestNoticeGoesWhenTheRequestRateTargetIsDropped(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, func(p *Policy) { p.RPSTarget = 100 })
	g.ingress.upgrade = true
	g.load(50, 10)
	g.tick()
	view, err := NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || view.Services[0].IngressNotice != NoticeControllerUpgrade {
		t.Fatalf("notice = %q, %v", view.Services[0].IngressNotice, err)
	}
	g.policy(t, nil) // the same policy without the request-rate target
	g.tick()
	view, err = NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || view.Services[0].IngressNotice != "" {
		t.Fatalf("notice = %q, %v; with no request-rate target there is nothing to upgrade for", view.Services[0].IngressNotice, err)
	}
}

func TestNoticeIsNotRaisedWithoutARequestRateTarget(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil) // CPU only
	g.ingress.upgrade = true
	g.load(50, 10)
	g.tick()
	view, err := NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || view.Services[0].IngressNotice != "" {
		t.Fatalf("notice = %q, %v; a policy with no request-rate target needs no upgrade", view.Services[0].IngressNotice, err)
	}
}

func TestNoProxyInstalledIsNotShownAsAnError(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(50, 10)
	g.ingress.syncErr = fmt.Errorf("%w: not installed", ErrIngressNotReady)
	g.tick()
	view, err := NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || view.Services[0].IngressError != "" {
		t.Fatalf("ingressError = %q, %v; an environment with no proxy is not a fault", view.Services[0].IngressError, err)
	}
}

func TestDeletedStackLosesItsPolicies(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.scaler.info = nil
	g.tick()
	if _, err := g.st.get(context.Background(), "shop", "web"); !errors.Is(err, ErrNoPolicy) {
		t.Fatalf("policy of a deleted stack survived: %v", err)
	}
}

func TestDisabledPolicyIsLeftAlone(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, func(p *Policy) { p.Enabled = false })
	g.load(900, 10)
	g.tick()
	if len(g.scaler.scales) != 0 {
		t.Fatalf("a disabled policy scaled: %+v", g.scaler.scales)
	}
}

func TestFailedScaleIsNotRecordedAsScaled(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	g.load(300, 10)
	g.scaler.err = errors.New("compose failed")
	g.tick()
	rec, err := g.st.get(context.Background(), "shop", "web")
	if err != nil {
		t.Fatal(err)
	}
	if rec.LastScaledAt != "" || len(g.audit.entries) != 0 || rec.LastDecision != "scale_failed" {
		t.Fatalf("a failed scale left state: %+v, audit %v", rec, g.audit.entries)
	}
}

func TestServiceRefusesToEnableAServiceThatCannotRunAsReplicas(t *testing.T) {
	g := newRig(t, 2)
	svc := NewService(g.st, g.scaler, g.ingress, g.engine.Forget, nil)
	p := Policy{StackName: "shop", Service: "api", Enabled: true, MinReplicas: 1, MaxReplicas: 3, CPUTarget: 70}
	var ns *stacksc.NotScalableError
	if _, err := svc.Set(context.Background(), "u1", p); !errors.As(err, &ns) || ns.Reason != stacksc.RefusalContainerName {
		t.Fatalf("enable err = %v", err)
	}
	p.Enabled = false
	if _, err := svc.Set(context.Background(), "u1", p); err != nil {
		t.Fatalf("disabling must always be allowed: %v", err)
	}
	p.Service, p.MinReplicas, p.MaxReplicas = "web", 4, 2
	if _, err := svc.Set(context.Background(), "u1", p); !errors.Is(err, ErrPolicyInvalid) {
		t.Fatalf("min above max err = %v", err)
	}
	p.Service, p.MinReplicas, p.MaxReplicas = "ghost", 1, 2
	if _, err := svc.Set(context.Background(), "u1", p); !errors.Is(err, ErrStackUnknown) {
		t.Fatalf("unknown service err = %v", err)
	}
}

func TestServiceViewListsEveryServiceWithRefusalsAndDefaults(t *testing.T) {
	g := newRig(t, 2)
	g.policy(t, nil)
	view, err := NewService(g.st, g.scaler, nil, nil, nil).View(context.Background(), "shop")
	if err != nil || len(view.Services) != 2 {
		t.Fatalf("view = %+v, %v", view, err)
	}
	web, api := view.Services[0], view.Services[1]
	if !web.Configured || !web.Policy.Enabled || web.Policy.MaxReplicas != 5 {
		t.Errorf("web = %+v", web)
	}
	if api.Configured || api.Policy.Enabled || api.Refusal != stacksc.RefusalContainerName {
		t.Errorf("api = %+v: off by default, with its refusal", api)
	}
}
