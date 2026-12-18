// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	metricsc "github.com/therealmcsparrow/mcharbor/core/contracts/metrics"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

const (
	// TickInterval is how often the loop looks at every enabled policy; the metrics collector
	// samples every 30 seconds, so a faster loop would only re-read the same numbers.
	TickInterval = 30 * time.Second
	// sampleWindow is how far back a container's samples are averaged: three collector ticks.
	sampleWindow = 90 * time.Second
	// minRateWindow is the shortest gap between two request counters a rate is computed over.
	minRateWindow = 5 * time.Second
	// actor is the name a scale is recorded and audited under.
	actor = "autoscaler"
)

// Replica is one running container of a compose service.
type Replica struct{ ID, Name string }

// ReplicaLister lists the running containers of one service of a compose project.
type ReplicaLister interface {
	Running(ctx context.Context, envID, project, service string) ([]Replica, error)
}

// Auditor writes an audit entry for something the loop did without a request.
type Auditor interface {
	LogWithUser(r *http.Request, userID, username string, e audit.Entry)
}

// Engine is the loop: on every tick the leader reads each enabled policy, measures its service,
// decides and, when the decision is to scale, scales through the stacks contract.
type Engine struct {
	st       *store
	scaler   stacksc.Scaler
	sampler  metricsc.ContainerSampler // nil when the metrics module is absent: CPU and memory read as unavailable
	ingress  IngressReader             // nil when no ingress plugin is loaded: the request rate reads as unavailable
	replicas ReplicaLister
	audit    Auditor
	log      *slog.Logger
	leader   func() bool
	now      func() time.Time

	mu       sync.Mutex
	counters map[string]counterReading
	aliases  map[string]string
	synced   map[string][]string
}

type counterReading struct {
	sum float64
	at  time.Time
}

// EngineDeps is what NewEngine needs; Sampler, Ingress and Audit may be nil.
type EngineDeps struct {
	Store    *store
	Scaler   stacksc.Scaler
	Sampler  metricsc.ContainerSampler
	Ingress  IngressReader
	Replicas ReplicaLister
	Audit    Auditor
	Log      *slog.Logger
	Leader   func() bool
	Now      func() time.Time
}

// NewEngine builds the loop. A nil Leader means this node is never the leader and nothing is scaled.
func NewEngine(d EngineDeps) *Engine {
	e := &Engine{st: d.Store, scaler: d.Scaler, sampler: d.Sampler, ingress: d.Ingress, replicas: d.Replicas, audit: d.Audit,
		log: d.Log, leader: d.Leader, now: d.Now, counters: map[string]counterReading{}, aliases: map[string]string{}, synced: map[string][]string{}}
	if e.log == nil {
		e.log = slog.Default()
	}
	if e.now == nil {
		e.now = time.Now
	}
	return e
}

func policyKey(stack, service string) string { return stack + "/" + service }

// Tick runs one pass over every enabled policy. It does nothing on a node that is not the leader,
// so two nodes of a cluster never scale the same service against each other.
func (e *Engine) Tick(ctx context.Context) {
	if e.leader == nil || !e.leader() {
		return
	}
	recs, err := e.st.enabled(ctx)
	if err != nil {
		e.log.Error("autoscaler: reading the enabled policies failed", "error", err)
		return
	}
	for _, rec := range recs {
		if ctx.Err() != nil {
			return
		}
		e.tickOne(ctx, rec)
	}
}

func (e *Engine) tickOne(ctx context.Context, rec Record) {
	info, err := e.scaler.Describe(ctx, rec.StackName)
	if err != nil {
		e.log.Warn("autoscaler: reading the stack failed", "stack", rec.StackName, "error", err)
		return
	}
	if info == nil {
		// The stack was deleted: its policy has nothing left to act on.
		if err := e.st.removeStack(ctx, rec.StackName); err != nil {
			e.log.Error("autoscaler: removing the policies of a deleted stack failed", "stack", rec.StackName, "error", err)
		}
		return
	}
	svc, found := serviceOf(info, rec.Service)
	switch {
	case !found:
		e.note(ctx, rec, "service_missing")
		return
	case svc.Refusal != "":
		e.note(ctx, rec, "refused_"+svc.Refusal)
		return
	}
	reps, err := e.replicas.Running(ctx, info.EnvironmentID, rec.StackName, rec.Service)
	if err != nil {
		e.log.Warn("autoscaler: listing replicas failed", "stack", rec.StackName, "service", rec.Service, "error", err)
		return
	}
	if len(reps) == 0 {
		// A stopped stack is the operator's choice; the autoscaler never starts one. A stack asleep
		// keeps its pause note until it wakes.
		if rec.LastDecision == DecisionPausedAsleep {
			return
		}
		e.note(ctx, rec, "no_running_replicas")
		return
	}
	e.syncIngress(ctx, rec, info.EnvironmentID, reps)
	now := e.now()
	obs := e.observe(ctx, rec, info.EnvironmentID, reps, now)
	d := Decide(rec.Policy, obs)
	if d.Action == ActionHold || d.Desired == len(reps) {
		e.note(ctx, rec, "hold: "+d.Reason)
		return
	}
	e.scale(ctx, rec, info, len(reps), d, now)
}

func serviceOf(info *stacksc.StackInfo, name string) (stacksc.ScaleService, bool) {
	for _, s := range info.Services {
		if s.Name == name {
			return s, true
		}
	}
	return stacksc.ScaleService{}, false
}

// observe reads CPU and memory from the recorded container samples and the request rate from the
// proxy's counters. Anything it cannot read stays unset, which Decide treats as unknown.
func (e *Engine) observe(ctx context.Context, rec Record, envID string, reps []Replica, now time.Time) Observation {
	o := Observation{Replicas: len(reps), Now: now}
	if t, err := time.Parse(time.RFC3339, rec.LastScaledAt); err == nil {
		o.LastScaled = t
	}
	if e.sampler != nil && (rec.CPUTarget > 0 || rec.MemoryTarget > 0) {
		ids := make([]string, len(reps))
		for i, r := range reps {
			ids[i] = r.ID
		}
		// Samples from before the last scale describe a different number of replicas, so the window
		// never reaches back past it: after a scale the loop waits for fresh readings.
		since := now.Add(-sampleWindow)
		if o.LastScaled.After(since) {
			since = o.LastScaled
		}
		samples, err := e.sampler.RecentContainerSamples(ctx, envID, ids, since)
		if err != nil {
			e.log.Warn("autoscaler: reading container samples failed", "stack", rec.StackName, "error", err)
		}
		var cpu, mem float64
		var cpuN, memN int
		for _, s := range samples {
			cpu += s.CPUPercent
			cpuN++
			if s.MemLimit > 0 {
				mem += float64(s.MemUsed) / float64(s.MemLimit) * 100
				memN++
			}
		}
		if cpuN > 0 {
			o.CPU, o.HasCPU = cpu/float64(cpuN), true
		}
		if memN > 0 {
			o.Memory, o.HasMemory = mem/float64(memN), true
		}
	}
	if rec.RPSTarget > 0 {
		if rate, ok := e.requestRate(ctx, rec, envID, reps, now); ok {
			o.RPS, o.HasRPS = rate/float64(len(reps)), true
		}
	} else {
		// No request-rate target, so no proxy notice applies.
		e.setNotice(ctx, rec, "")
	}
	return o
}

// requestRate differences the proxy's request counter for the hosts that front this service
// between two ticks. A counter that went down means the proxy restarted; that tick sets a new
// baseline and reads as unknown.
func (e *Engine) requestRate(ctx context.Context, rec Record, envID string, reps []Replica, now time.Time) (float64, bool) {
	if e.ingress == nil {
		return 0, false
	}
	metrics, err := e.ingress.HostMetrics(ctx, rec.UpdatedBy, envID)
	if err != nil {
		e.log.Debug("autoscaler: reading the request counters failed", "stack", rec.StackName, "error", err)
		return 0, false
	}
	if metrics.UpgradeRequired {
		e.setNotice(ctx, rec, NoticeControllerUpgrade)
		return 0, false
	}
	e.setNotice(ctx, rec, "")
	hosts := metrics.Hosts
	key := policyKey(rec.StackName, rec.Service)
	e.mu.Lock()
	defer e.mu.Unlock()
	names := []string{rec.Service}
	if a := e.aliases[key]; a != "" {
		names = append(names, a)
	}
	for _, r := range reps {
		names = append(names, r.Name)
	}
	var sum float64
	for _, h := range hosts {
		if slices.ContainsFunc(h.Targets, func(t string) bool { return slices.Contains(names, t) }) {
			sum += h.Requests
		}
	}
	prev, had := e.counters[key]
	e.counters[key] = counterReading{sum: sum, at: now}
	if !had || sum < prev.sum || now.Sub(prev.at) < minRateWindow {
		return 0, false
	}
	return (sum - prev.sum) / now.Sub(prev.at).Seconds(), true
}

// syncIngress puts the replicas behind the proxy's service name whenever the set of replicas has
// changed since the last sync (a scale, a recreate, a restart of the process). Without an ingress
// plugin, or without a proxy installed, it quietly does nothing.
func (e *Engine) syncIngress(ctx context.Context, rec Record, envID string, reps []Replica) {
	if e.ingress == nil {
		return
	}
	ids := make([]string, len(reps))
	for i, r := range reps {
		ids[i] = r.ID
	}
	slices.Sort(ids)
	key := policyKey(rec.StackName, rec.Service)
	e.mu.Lock()
	same := slices.Equal(e.synced[key], ids)
	e.mu.Unlock()
	if same {
		return
	}
	alias, err := e.ingress.SyncUpstream(ctx, rec.UpdatedBy, envID, rec.StackName, rec.Service)
	switch {
	case errors.Is(err, ErrNoIngress), errors.Is(err, ErrIngressNotReady):
		// No plugin, no operator to act as, or no proxy installed here: nothing to register with.
		e.setIngressError(ctx, rec, "")
		return
	case err != nil:
		e.log.Warn("autoscaler: putting the replicas behind the proxy failed", "stack", rec.StackName, "service", rec.Service, "error", err)
		e.setIngressError(ctx, rec, err.Error())
		return
	}
	e.setIngressError(ctx, rec, "")
	e.mu.Lock()
	e.synced[key], e.aliases[key] = ids, alias
	e.mu.Unlock()
}

// setNotice keeps a non-error remark about the proxy on the policy, such as that its controller needs
// an upgrade, and writes only when it differs from what is stored.
func (e *Engine) setNotice(ctx context.Context, rec Record, notice string) {
	if rec.IngressNotice == notice {
		return
	}
	if err := e.st.setIngressNotice(ctx, rec.ID, notice); err != nil {
		e.log.Error("autoscaler: recording a proxy notice failed", "stack", rec.StackName, "error", err)
	}
}

// setIngressError keeps the last proxy sync failure on the policy so the Autoscaling tab can show
// it, and writes only when it differs from what is stored.
func (e *Engine) setIngressError(ctx context.Context, rec Record, msg string) {
	if rec.IngressError == msg {
		return
	}
	if err := e.st.setIngressError(ctx, rec.ID, msg); err != nil {
		e.log.Error("autoscaler: recording a proxy sync error failed", "stack", rec.StackName, "error", err)
	}
}

// Forget drops what the loop remembers about a service's proxy registration, so the next check
// registers it again. A policy that was turned off and on again must not trust an old registration.
func (e *Engine) Forget(stack, service string) {
	key := policyKey(stack, service)
	e.mu.Lock()
	delete(e.synced, key)
	delete(e.aliases, key)
	delete(e.counters, key)
	e.mu.Unlock()
}

// OnDeployed re-registers the replicas of every enabled service of a stack that was just deployed.
// A deploy recreates the containers, and a recreated replica has left the ingress network, so waiting
// for the next tick would leave the proxy with no member for up to a whole interval.
func (e *Engine) OnDeployed(ctx context.Context, d stacksc.Deploy) {
	recs, err := e.st.forStack(ctx, d.StackName)
	if err != nil {
		e.log.Warn("autoscaler: reading the policies of a deployed stack failed", "stack", d.StackName, "error", err)
		return
	}
	for _, rec := range recs {
		if !rec.Enabled {
			continue
		}
		e.mu.Lock()
		delete(e.synced, policyKey(rec.StackName, rec.Service))
		e.mu.Unlock()
		reps, err := e.replicas.Running(ctx, d.EnvironmentID, rec.StackName, rec.Service)
		if err != nil {
			e.log.Warn("autoscaler: listing replicas after a deploy failed", "stack", rec.StackName, "service", rec.Service, "error", err)
			continue
		}
		if len(reps) > 0 {
			e.syncIngress(ctx, rec, d.EnvironmentID, reps)
		}
	}
}

// scale applies a decision through the stacks contract, then records and audits it.
func (e *Engine) scale(ctx context.Context, rec Record, info *stacksc.StackInfo, from int, d Decision, now time.Time) {
	reason := fmt.Sprintf("%s: %s", d.Action, d.Reason)
	err := e.scaler.Scale(ctx, stacksc.ScaleRequest{StackName: rec.StackName, Service: rec.Service, Replicas: d.Desired, Actor: actor, Reason: d.Reason})
	var ns *stacksc.NotScalableError
	switch {
	case errors.Is(err, stacksc.ErrScaleBusy):
		// A deploy is running; the scale is skipped without starting a cooldown and tried again next tick.
		e.note(ctx, rec, "deploy_in_progress")
		return
	case errors.As(err, &ns):
		e.note(ctx, rec, "refused_"+ns.Reason)
		return
	case err != nil:
		e.log.Error("autoscaler: scaling failed", "stack", rec.StackName, "service", rec.Service, "from", from, "to", d.Desired, "error", err)
		e.note(ctx, rec, "scale_failed")
		return
	}
	decision := fmt.Sprintf("%s %d -> %d (%s)", d.Action, from, d.Desired, d.Reason)
	if err := e.st.setScaled(ctx, rec.ID, now, decision); err != nil {
		e.log.Error("autoscaler: recording a scale failed", "stack", rec.StackName, "error", err)
	}
	if e.audit != nil {
		e.audit.LogWithUser(nil, "", actor, audit.Entry{
			Action: "stack.autoscale", Severity: "info", EntityType: "stack", EntityID: info.ID, EntityName: rec.StackName,
			EnvironmentID: info.EnvironmentID,
			Details:       fmt.Sprintf("service=%s replicas=%d->%d %s", rec.Service, from, d.Desired, reason),
			StateBefore:   fmt.Sprintf("replicas=%d", from), StateAfter: fmt.Sprintf("replicas=%d", d.Desired),
		})
	}
	// The replicas changed, so the proxy must learn the new set on the next tick.
	e.mu.Lock()
	delete(e.synced, policyKey(rec.StackName, rec.Service))
	e.mu.Unlock()
	if reps, err := e.replicas.Running(ctx, info.EnvironmentID, rec.StackName, rec.Service); err == nil {
		e.syncIngress(ctx, rec, info.EnvironmentID, reps)
	}
}

// note stores what the loop decided when it did not scale, only when it differs from the last note.
func (e *Engine) note(ctx context.Context, rec Record, decision string) {
	if rec.LastDecision == decision {
		return
	}
	if err := e.st.setDecision(ctx, rec.ID, decision); err != nil {
		e.log.Error("autoscaler: recording a decision failed", "stack", rec.StackName, "error", err)
	}
}
