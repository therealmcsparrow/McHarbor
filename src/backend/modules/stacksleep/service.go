// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Bounds of a policy.
const (
	MinIdleMinutes     = 1
	MaxIdleMinutes     = 7 * 24 * 60
	DefaultIdleMinutes = 15
	MinHoldSeconds     = 5
	MaxHoldSeconds     = 300
)

// Service sentinels the handler maps onto i18n codes.
var (
	ErrStackUnknown   = errors.New("stacksleep: no managed stack of that name")
	ErrPolicyInvalid  = errors.New("stacksleep: the idle or hold time is out of range")
	ErrWakeURLInvalid = errors.New("stacksleep: the wake address is missing or not a plain http(s) base URL")
	ErrSelfStack      = errors.New("stacksleep: the stack runs McHarbor itself")
	// ErrWakeNetworkJoined refuses a stack one of whose containers is on the proxy's wake network.
	ErrWakeNetworkJoined = errors.New("stacksleep: a container of the stack is on the wake network")
)

var wakeHostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9_.-]{0,252})$`)

// NormalizeWakeURL checks a wake address and returns it without a trailing slash. It is the base the
// proxy reaches McHarbor at; WakePath is appended to it, so it carries no path of its own, and nothing
// that could be read as Caddyfile syntax.
func NormalizeWakeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n{}\"'\\#?@") {
		return "", ErrWakeURLInvalid
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", ErrWakeURLInvalid
	}
	if u.Path != "" && u.Path != "/" {
		return "", ErrWakeURLInvalid
	}
	if !wakeHostRe.MatchString(u.Hostname()) {
		return "", ErrWakeURLInvalid
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return "", ErrWakeURLInvalid
		}
	}
	return u.Scheme + "://" + u.Host, nil
}

// Validate checks a policy's bounds and fills the default hold time.
func (p *Policy) Validate() error {
	if p.HoldSeconds == 0 {
		p.HoldSeconds = DefaultHoldSeconds
	}
	if p.IdleMinutes < MinIdleMinutes || p.IdleMinutes > MaxIdleMinutes || p.HoldSeconds < MinHoldSeconds || p.HoldSeconds > MaxHoldSeconds {
		return ErrPolicyInvalid
	}
	return nil
}

// View is a stack's Sleep tab: its policy (a disabled default when none is saved) and where it stands.
type View struct {
	Record
	Configured bool `json:"configured"`
	// Hosts are the hostnames that front the stack, as the caller may see them; empty when none does or
	// the caller may not read the proxy.
	Hosts []string `json:"hosts"`
	// IngressAvailable says whether a loaded plugin can park routes at all.
	IngressAvailable bool `json:"ingressAvailable"`
	// Self marks the stack that runs McHarbor, which can never sleep.
	Self bool `json:"self"`
	// DefaultWakeURL is the wake address an empty one falls back to, from MCHARBOR_WAKE_URL.
	DefaultWakeURL string `json:"defaultWakeUrl"`
}

// Service is the policy side of the module: read and save policies, and wake a stack by hand.
type Service struct {
	st             *store
	stacks         StackReader
	ingress        Ingress
	ctrl           Waker
	defaultWakeURL string
	now            func() time.Time
}

// NewService builds the service. defaultWakeURL is the wake address used when a policy leaves its own empty.
func NewService(st *store, stacks StackReader, ingress Ingress, ctrl Waker, defaultWakeURL string) *Service {
	return &Service{st: st, stacks: stacks, ingress: ingress, ctrl: ctrl, defaultWakeURL: defaultWakeURL, now: time.Now}
}

func (s *Service) ingressAvailable() bool { return s.ingress != nil && s.ingress.Available() }

// View returns the stack's policy and state. userID is the caller, as whom the proxy is read.
func (s *Service) View(ctx context.Context, userID, stack string) (*View, error) {
	info, err := s.stacks.Describe(ctx, stack)
	if err != nil {
		return nil, fmt.Errorf("reading the stack: %w", err)
	}
	if info == nil {
		return nil, ErrStackUnknown
	}
	v := &View{Hosts: []string{}, IngressAvailable: s.ingressAvailable(), Self: isSelf(info), DefaultWakeURL: s.defaultWakeURL}
	rec, err := s.st.get(ctx, stack)
	switch {
	case errors.Is(err, ErrNoPolicy):
		v.Record = Record{Policy: Policy{StackName: info.Name, IdleMinutes: DefaultIdleMinutes, HoldSeconds: DefaultHoldSeconds},
			EnvironmentID: info.EnvironmentID, State: StateAwake}
	case err != nil:
		return nil, err
	default:
		v.Record, v.Configured = rec, true
	}
	if v.IngressAvailable {
		if hosts, err := s.ingress.Hosts(ctx, userID, info.EnvironmentID); err == nil {
			if _, _, names := stackRequests(hosts, info.Name); names != nil {
				v.Hosts = names
			}
		}
	}
	return v, nil
}

// Set validates and saves a stack's policy. Turning one on needs a stack that is not McHarbor's own, an
// ingress plugin that can park routes, at least one route that fronts the stack and a wake address.
// Turning off a policy whose stack is asleep wakes it first, so no stack is left stopped with no way back.
func (s *Service) Set(ctx context.Context, userID string, p Policy) (*Record, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	wake := strings.TrimSpace(p.WakeURL)
	if wake == "" {
		wake = s.defaultWakeURL
	}
	if wake != "" {
		norm, err := NormalizeWakeURL(wake)
		if err != nil {
			return nil, err
		}
		wake = norm
	}
	if p.Enabled && wake == "" {
		return nil, ErrWakeURLInvalid
	}
	p.WakeURL = wake
	info, err := s.stacks.Describe(ctx, p.StackName)
	if err != nil {
		return nil, fmt.Errorf("reading the stack: %w", err)
	}
	if info == nil {
		return nil, ErrStackUnknown
	}
	if p.Enabled {
		if isSelf(info) {
			return nil, ErrSelfStack
		}
		if !s.ingressAvailable() {
			return nil, ErrNoIngress
		}
		hosts, err := s.ingress.Hosts(ctx, userID, info.EnvironmentID)
		if err != nil {
			return nil, err
		}
		if _, routed, _ := stackRequests(hosts, info.Name); !routed {
			return nil, ErrNoRoute
		}
		// A stack on the wake network could reach McHarbor directly; the plugin refuses to park it too.
		if members, err := s.ingress.WakeMembers(ctx, userID, info.EnvironmentID); err == nil {
			for _, m := range members {
				if m.Project == info.Name {
					return nil, ErrWakeNetworkJoined
				}
			}
		}
	}
	prev, err := s.st.get(ctx, p.StackName)
	existed := err == nil
	if err != nil && !errors.Is(err, ErrNoPolicy) {
		return nil, err
	}
	if existed && !p.Enabled && (prev.State != StateAwake || prev.tokenHash != "") {
		if err := s.await(ctx, s.ctrl.Wake(ctx, p.StackName, userID, actorSleep, "trigger=policy_disabled")); err != nil {
			return nil, err
		}
	}
	restartIdle := p.Enabled && (!existed || !prev.Enabled)
	if err := s.st.upsert(ctx, p, info.EnvironmentID, userID, s.now(), restartIdle); err != nil {
		return nil, err
	}
	rec, err := s.st.get(ctx, p.StackName)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// WakeNow wakes a sleeping stack by hand and waits for it, returning the stack's environment for the
// caller's audit entry. An awake stack is left as it is.
func (s *Service) WakeNow(ctx context.Context, userID, actor, stack string) (string, error) {
	rec, err := s.st.get(ctx, stack)
	if errors.Is(err, ErrNoPolicy) {
		return "", ErrStackUnknown
	}
	if err != nil {
		return "", err
	}
	if rec.State == StateAwake && rec.tokenHash == "" {
		return rec.EnvironmentID, nil
	}
	return rec.EnvironmentID, s.await(ctx, s.ctrl.Wake(ctx, stack, userID, actor, "trigger=manual"))
}

func (s *Service) await(ctx context.Context, call *WakeCall) error {
	select {
	case <-call.Done():
		return call.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
