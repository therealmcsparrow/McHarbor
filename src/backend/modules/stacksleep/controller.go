// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

const (
	// TickInterval is how often the leader looks at every policy; the proxy's counters change no
	// faster than requests arrive, and an idle time is counted in minutes.
	TickInterval = 30 * time.Second
	// wakeTimeout bounds one wake from the first request to the routes given back, whoever waits on it.
	wakeTimeout = 3 * time.Minute
	// actorSleep is the name a sleep, and a wake a request caused, is recorded and audited under.
	actorSleep = "stack-sleep"
)

// busyRetry is how long a wake waits before asking again while a deploy holds the stack; a test shortens it.
var busyRetry = time.Second

// readyPoll is how often a started stack is checked for readiness, and readyTimeout how long a wake waits
// for it before giving the routes back anyway: the stack runs, so leaving it behind the wake handler would
// only keep visitors on the starting page. Tests shorten both.
var (
	readyPoll    = time.Second
	readyTimeout = 2 * time.Minute
)

// The codes LastError carries for a condition rather than a failure with a cause.
const (
	noteNoRoute   = "no_route"
	noteSelf      = "self"
	noteBusy      = "deploy_in_progress"
	noteNoIngress = "no_ingress"
	noteNotReady  = "not_ready"
)

// StackReader reads a managed stack; the stacks scaler provides it, and a service refused as
// stacksc.RefusalSelf marks the stack that runs McHarbor.
type StackReader interface {
	Describe(ctx context.Context, name string) (*stacksc.StackInfo, error)
}

// Auditor writes an audit entry for something done without a request.
type Auditor interface {
	LogWithUser(r *http.Request, userID, username string, e audit.Entry)
}

// Deps is what NewController needs; Audit and Log may be nil.
type Deps struct {
	Store   *store
	Stacks  StackReader
	Sleeper stacksc.Sleeper
	Ingress Ingress
	Audit   Auditor
	Log     *slog.Logger
	Leader  func() bool
	Now     func() time.Time
	// Guard, when set, is armed with McHarbor's current addresses on the plugin's wake networks. SelfIDs
	// and LocalIPs name this process's container and interface addresses (read from the system when nil).
	Guard    *WakeGuard
	SelfIDs  func() []string
	LocalIPs func() []string
}

// Controller puts idle stacks to sleep and wakes them. The loop runs on the leader only; a wake may
// start on any node a request reaches, and a per-stack lock keeps a sleep and a wake from interleaving.
type Controller struct {
	st       *store
	stacks   StackReader
	sleeper  stacksc.Sleeper
	ingress  Ingress
	audit    Auditor
	log      *slog.Logger
	leader   func() bool
	now      func() time.Time
	guard    *WakeGuard
	selfIDs  func() []string
	localIPs func() []string
	// probeFallback remembers the stacks whose proxy cannot probe, so the fallback is logged once each.
	probeFallback sync.Map
	// lockStack is the per-stack lock; a test replaces it to show the in-flight dedupe on its own.
	lockStack func(stack string) func()

	mu       sync.Mutex
	locks    map[string]*sync.Mutex
	inflight map[string]*WakeCall
}

// WakeCall is one wake that every request for the stack waits on, so concurrent requests wake it once.
type WakeCall struct {
	done chan struct{}
	err  error
}

// Done is closed when the wake has finished; Err is then its outcome.
func (c *WakeCall) Done() <-chan struct{} { return c.done }

// Err is the wake's outcome, valid once Done is closed.
func (c *WakeCall) Err() error { return c.err }

// NewController builds the controller. A nil Leader means the loop never runs here.
func NewController(d Deps) *Controller {
	c := &Controller{st: d.Store, stacks: d.Stacks, sleeper: d.Sleeper, ingress: d.Ingress, audit: d.Audit, log: d.Log,
		leader: d.Leader, now: d.Now, guard: d.Guard, selfIDs: d.SelfIDs, localIPs: d.LocalIPs,
		locks: map[string]*sync.Mutex{}, inflight: map[string]*WakeCall{}}
	if c.log == nil {
		c.log = slog.Default()
	}
	if c.now == nil {
		c.now = time.Now
	}
	if c.selfIDs == nil {
		c.selfIDs = selfContainerIDs
	}
	if c.localIPs == nil {
		c.localIPs = localIPs
	}
	c.lockStack = c.lock
	return c
}

// RefreshGuard re-arms the guard from what each environment's proxy reports on its wake network now:
// a member that is this process's container, at an address this process has right now. Nothing is
// remembered between calls, so a removed or recreated network, or a subnet Docker gave to another of
// McHarbor's networks, never leaves a stale address armed. When an environment cannot be asked, the
// addresses armed before are kept only while they are still this process's addresses; the same holds
// when the ingress plugin is unloaded, so nothing stale outlives it.
func (c *Controller) RefreshGuard(ctx context.Context) {
	if c.guard == nil {
		return
	}
	local := c.localIPs()
	if c.ingress == nil || !c.ingress.Available() {
		c.guard.Set(c.stillLocal(local, nil))
		return
	}
	scopes, err := c.st.wakeScopes(ctx)
	if err != nil {
		c.log.Warn("stacksleep: reading the environments to guard failed", "error", err)
		return
	}
	self := c.selfIDs()
	var armed []string
	incomplete := false
	for envID, userID := range scopes {
		members, err := c.ingress.WakeMembers(ctx, userID, envID)
		if err != nil {
			c.log.Debug("stacksleep: reading the wake network failed", "environment", envID, "error", err)
			incomplete = true
			continue
		}
		armed = append(armed, armFor(members, self, local)...)
	}
	if incomplete {
		armed = c.stillLocal(local, armed)
	}
	c.guard.Set(armed)
}

// stillLocal adds to armed the addresses the guard holds that are still this process's own.
func (c *Controller) stillLocal(local, armed []string) []string {
	isLocal := map[string]bool{}
	for _, ip := range local {
		isLocal[ip] = true
	}
	for _, ip := range c.guard.Armed() {
		if isLocal[ip] {
			armed = appendUnique(armed, ip)
		}
	}
	return armed
}

func (c *Controller) lock(stack string) func() {
	c.mu.Lock()
	l := c.locks[stack]
	if l == nil {
		l = &sync.Mutex{}
		c.locks[stack] = l
	}
	c.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// hashToken is how a wake token is stored and looked up; the token itself is only ever in the proxy config.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generating a wake token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// isSelf reports whether the stack runs McHarbor, which the stacks module marks on every service.
func isSelf(info *stacksc.StackInfo) bool {
	for _, s := range info.Services {
		if s.Refusal == stacksc.RefusalSelf {
			return true
		}
	}
	return false
}

// Tick runs one pass over every watched policy on the leader.
func (c *Controller) Tick(ctx context.Context) {
	if c.leader == nil || !c.leader() {
		return
	}
	recs, err := c.st.watched(ctx)
	if err != nil {
		c.log.Error("stacksleep: reading the policies failed", "error", err)
		return
	}
	hosts := map[string][]HostMetric{}
	for _, rec := range recs {
		if ctx.Err() != nil {
			return
		}
		c.tickOne(ctx, rec, hosts)
	}
}

func (c *Controller) tickOne(ctx context.Context, rec Record, cache map[string][]HostMetric) {
	switch {
	case rec.State == StateAsleep || rec.State == StateWaking:
		c.watchAsleep(ctx, rec)
		return
	case rec.tokenHash != "":
		// A wake started the stack but could not give the routes back; try again.
		c.releaseRoutes(ctx, rec)
		return
	case !rec.Enabled:
		return
	}
	info, err := c.stacks.Describe(ctx, rec.StackName)
	if err != nil {
		c.log.Warn("stacksleep: reading the stack failed", "stack", rec.StackName, "error", err)
		return
	}
	if info == nil {
		if err := c.st.remove(ctx, rec.StackName); err != nil {
			c.log.Error("stacksleep: removing the policy of a deleted stack failed", "stack", rec.StackName, "error", err)
		}
		return
	}
	if isSelf(info) {
		c.note(ctx, rec, noteSelf)
		return
	}
	if c.ingress == nil || !c.ingress.Available() {
		c.note(ctx, rec, noteNoIngress)
		return
	}
	key := info.EnvironmentID + "|" + rec.UpdatedBy
	hosts, ok := cache[key]
	if !ok {
		if hosts, err = c.ingress.Hosts(ctx, rec.UpdatedBy, info.EnvironmentID); err != nil {
			c.log.Debug("stacksleep: reading the request counters failed", "stack", rec.StackName, "error", err)
			return
		}
		cache[key] = hosts
	}
	sum, routed, _ := stackRequests(hosts, rec.StackName)
	if !routed {
		c.note(ctx, rec, noteNoRoute)
		return
	}
	running, err := c.sleeper.Running(ctx, rec.StackName)
	if err != nil || running == 0 {
		// A stack someone stopped is left alone: there is nothing to put to sleep.
		return
	}
	now := c.now()
	last := rec.LastRequestAt
	switch {
	case !rec.counterSeen || sum < rec.counter:
		// A first reading, or a proxy that restarted: take it as the new baseline.
	case sum > rec.counter:
		last = stamp(now)
	}
	if !rec.counterSeen || sum != rec.counter || last != rec.LastRequestAt {
		if err := c.st.setCounter(ctx, rec.ID, sum, last); err != nil {
			c.log.Error("stacksleep: recording the request counter failed", "stack", rec.StackName, "error", err)
			return
		}
	}
	c.note(ctx, rec, "")
	since, err := time.Parse(time.RFC3339, last)
	if err != nil || now.Sub(since) < time.Duration(rec.IdleMinutes)*time.Minute {
		return
	}
	c.sleep(ctx, rec, info.EnvironmentID, now.Sub(since))
}

// sleep parks the stack's routes under a fresh token, then stops its containers. Anything that fails
// gives the routes back, so a stack is never left running behind the wake handler or stopped with no
// way to wake it.
func (c *Controller) sleep(ctx context.Context, rec Record, envID string, idle time.Duration) {
	unlock := c.lockStack(rec.StackName)
	defer unlock()
	token, err := newToken()
	if err != nil {
		c.log.Error("stacksleep: "+err.Error(), "stack", rec.StackName)
		return
	}
	if err := c.st.setAsleep(ctx, rec.ID, hashToken(token), c.now()); err != nil {
		c.log.Error("stacksleep: recording the sleep failed", "stack", rec.StackName, "error", err)
		return
	}
	undo := func(code string) {
		if err := c.ingress.Release(ctx, rec.UpdatedBy, envID, rec.StackName); err != nil && !errors.Is(err, ErrNoRoute) {
			c.log.Warn("stacksleep: giving the routes back after a failed sleep failed", "stack", rec.StackName, "error", err)
			code = err.Error()
		} else if err := c.st.clearToken(ctx, rec.ID); err != nil {
			c.log.Error("stacksleep: clearing the wake token failed", "stack", rec.StackName, "error", err)
		}
		if err := c.st.setState(ctx, rec.ID, StateAwake); err != nil {
			c.log.Error("stacksleep: recording the sleep state failed", "stack", rec.StackName, "error", err)
		}
		c.note(ctx, rec, code)
	}
	if err := c.ingress.Park(ctx, rec.UpdatedBy, envID, rec.StackName, rec.WakeURL+WakePath, token); err != nil {
		// The plugin's own (redacted) reason is kept: a refusal may be a missing route or a stack that
		// joined the wake network, and the plugin says which.
		c.log.Warn("stacksleep: parking the routes failed", "stack", rec.StackName, "error", err)
		undo(err.Error())
		return
	}
	// Parking may have joined McHarbor to the wake network just now.
	c.RefreshGuard(ctx)
	reason := fmt.Sprintf("no requests for %d minutes", int(idle.Minutes()))
	err = c.sleeper.Sleep(ctx, stacksc.PowerRequest{StackName: rec.StackName, Actor: actorSleep, Reason: reason})
	switch {
	case errors.Is(err, stacksc.ErrScaleBusy):
		undo(noteBusy)
		return
	case errors.Is(err, stacksc.ErrStackIsSelf):
		undo(noteSelf)
		return
	case err != nil:
		c.log.Error("stacksleep: stopping the stack failed", "stack", rec.StackName, "error", err)
		undo(err.Error())
		return
	}
	c.record(rec, envID, "stack.sleep", "", actorSleep, reason)
}

// watchAsleep wakes the bookkeeping of a stack that came up without the wake handler (an operator
// started it, or a deploy ran): its routes go back and it counts as awake. A wake interrupted by a
// restart is finished the same way, or put back to sleep when the stack is still down.
func (c *Controller) watchAsleep(ctx context.Context, rec Record) {
	running, err := c.sleeper.Running(ctx, rec.StackName)
	if err != nil {
		if errors.Is(err, stacksc.ErrStackNotFound) {
			if err := c.st.remove(ctx, rec.StackName); err != nil {
				c.log.Error("stacksleep: removing the policy of a deleted stack failed", "stack", rec.StackName, "error", err)
			}
		}
		return
	}
	if running == 0 {
		if rec.State == StateWaking && c.inFlight(rec.StackName) == nil {
			if err := c.st.setState(ctx, rec.ID, StateAsleep); err != nil {
				c.log.Error("stacksleep: recording the sleep state failed", "stack", rec.StackName, "error", err)
			}
		}
		return
	}
	if c.inFlight(rec.StackName) != nil {
		return
	}
	unlock := c.lockStack(rec.StackName)
	defer unlock()
	if err := c.st.setAwake(ctx, rec.ID, c.now()); err != nil {
		c.log.Error("stacksleep: recording the wake failed", "stack", rec.StackName, "error", err)
		return
	}
	c.releaseRoutes(ctx, rec)
}

// releaseRoutes gives a woken stack's routes back and, once they are, closes the wake handler to it.
func (c *Controller) releaseRoutes(ctx context.Context, rec Record) {
	if c.ingress == nil {
		return
	}
	envID := rec.EnvironmentID
	err := c.ingress.Release(ctx, rec.UpdatedBy, envID, rec.StackName)
	if err != nil && !errors.Is(err, ErrNoRoute) {
		c.log.Warn("stacksleep: giving the routes back failed", "stack", rec.StackName, "error", err)
		c.note(ctx, rec, err.Error())
		return
	}
	if err := c.st.clearToken(ctx, rec.ID); err != nil {
		c.log.Error("stacksleep: clearing the wake token failed", "stack", rec.StackName, "error", err)
	}
	c.RefreshGuard(ctx)
}

func (c *Controller) inFlight(stack string) *WakeCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.inflight[stack]
}

// Wake starts the stack once however many callers ask: the first caller's wake runs detached from its
// request, bounded by wakeTimeout, and every caller waits on the same call. userID and actor name who
// is recorded as having woken it, and detail (the trigger and, for a visitor, the client address) goes
// on the audit entry of the caller that started the wake.
func (c *Controller) Wake(ctx context.Context, stack, userID, actor, detail string) *WakeCall {
	c.mu.Lock()
	if call := c.inflight[stack]; call != nil {
		c.mu.Unlock()
		return call
	}
	call := &WakeCall{done: make(chan struct{})}
	c.inflight[stack] = call
	c.mu.Unlock()
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), wakeTimeout)
	// goroutine lifecycle: bounded by wakeTimeout; it closes done and leaves the in-flight map on return.
	go func() {
		defer cancel()
		call.err = c.wake(wctx, stack, userID, actor, detail)
		c.mu.Lock()
		delete(c.inflight, stack)
		c.mu.Unlock()
		close(call.done)
	}()
	return call
}

func (c *Controller) wake(ctx context.Context, stack, userID, actor, detail string) error {
	unlock := c.lockStack(stack)
	defer unlock()
	rec, err := c.st.get(ctx, stack)
	if err != nil {
		return err
	}
	if rec.State == StateAwake {
		if rec.tokenHash != "" {
			c.releaseRoutes(ctx, rec)
		}
		return nil
	}
	if err := c.st.setState(ctx, rec.ID, StateWaking); err != nil {
		return err
	}
	if err := c.start(ctx, rec, actor); err != nil {
		if sErr := c.st.setState(ctx, rec.ID, StateAsleep); sErr != nil {
			c.log.Error("stacksleep: recording the sleep state failed", "stack", stack, "error", sErr)
		}
		c.note(ctx, rec, err.Error())
		return errors.New(redact.ErrorDetail(err.Error()))
	}
	ready := c.awaitReady(ctx, rec)
	if err := c.st.setAwake(ctx, rec.ID, c.now()); err != nil {
		return err
	}
	if !ready {
		c.note(ctx, Record{ID: rec.ID, Policy: rec.Policy}, noteNotReady)
	}
	c.releaseRoutes(ctx, rec)
	c.recordUser(rec, "stack.wake", userID, actor, detail)
	return nil
}

// awaitReady holds the wake until the stack is up: its running containers report healthy where they
// have a healthcheck, and every parked route's target accepts a connection from the proxy. Waiting
// requests keep their hold and browsers keep the starting page meanwhile. It gives up after readyTimeout
// and reports false; the caller then gives the routes back all the same.
func (c *Controller) awaitReady(ctx context.Context, rec Record) bool {
	wctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	for {
		if c.ready(wctx, rec) {
			return true
		}
		select {
		case <-wctx.Done():
			c.log.Warn("stacksleep: the woken stack did not become ready in time; giving its routes back anyway", "stack", rec.StackName)
			return false
		case <-time.After(readyPoll):
		}
	}
}

func (c *Controller) ready(ctx context.Context, rec Record) bool {
	up, err := c.sleeper.Ready(ctx, rec.StackName)
	if err != nil || !up {
		return false
	}
	if c.ingress == nil {
		return true
	}
	answers, unsupported, err := c.ingress.Probe(ctx, rec.UpdatedBy, rec.EnvironmentID, rec.StackName)
	if err != nil {
		c.log.Debug("stacksleep: probing the woken stack's routes failed", "stack", rec.StackName, "error", err)
		return false
	}
	if unsupported {
		if _, seen := c.probeFallback.LoadOrStore(rec.StackName, true); !seen {
			c.log.Warn("stacksleep: the proxy cannot probe route targets; readiness relies on the stack's healthchecks only", "stack", rec.StackName)
		}
	}
	return answers
}

// start runs the wake through the stacks contract, waiting out a deploy that holds the stack. A deploy
// that brings the stack up on its own counts as the wake.
func (c *Controller) start(ctx context.Context, rec Record, actor string) error {
	for {
		err := c.sleeper.Wake(ctx, stacksc.PowerRequest{StackName: rec.StackName, Actor: actor, Reason: "woken by " + actor})
		if !errors.Is(err, stacksc.ErrScaleBusy) {
			return err
		}
		if n, rErr := c.sleeper.Running(ctx, rec.StackName); rErr == nil && n > 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for a running deploy of %s: %w", rec.StackName, stacksc.ErrScaleBusy)
		case <-time.After(busyRetry):
		}
	}
}

// note keeps the last condition or failure on the policy, writing only when it changed. A failure's text
// may carry compose or Docker output, so it is redacted before it is stored and shown.
func (c *Controller) note(ctx context.Context, rec Record, msg string) {
	msg = redact.ErrorDetail(msg)
	if rec.LastError == msg {
		return
	}
	if err := c.st.setError(ctx, rec.ID, msg); err != nil {
		c.log.Error("stacksleep: recording a note failed", "stack", rec.StackName, "error", err)
	}
}

func (c *Controller) record(rec Record, envID, action, userID, actor, details string) {
	if c.audit == nil {
		return
	}
	c.audit.LogWithUser(nil, userID, actor, audit.Entry{
		Action: action, Severity: "info", EntityType: "stack", EntityName: rec.StackName, EnvironmentID: envID, Details: details,
	})
}

func (c *Controller) recordUser(rec Record, action, userID, actor, details string) {
	c.record(rec, rec.EnvironmentID, action, userID, actor, details)
}
