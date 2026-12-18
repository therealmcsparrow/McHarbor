// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// ErrStackUnknown is returned when McHarbor manages no stack or service of that name.
var ErrStackUnknown = errors.New("autoscaler: no managed stack or service of that name")

// ServiceView is one service of a stack with its policy. Refusal is why the service cannot be
// autoscaled, empty when it can; Policy is the saved one, or a disabled default.
type ServiceView struct {
	Name         string `json:"name"`
	Refusal      string `json:"refusal"`
	Policy       Policy `json:"policy"`
	Configured   bool   `json:"configured"`
	LastScaledAt string `json:"lastScaledAt"`
	LastDecision string `json:"lastDecision"`
	// IngressError is why the proxy could not be told about the replicas, empty when it could.
	IngressError string `json:"ingressError"`
	// IngressNotice is a code for a remark about the proxy that is not a failure; see Record.
	IngressNotice string `json:"ingressNotice"`
}

// StackView is a stack's autoscaling page: every service of its compose file.
type StackView struct {
	Stack         string        `json:"stack"`
	EnvironmentID string        `json:"environmentId"`
	Services      []ServiceView `json:"services"`
}

// Service is the policy side of the module: read, validate and save policies.
type Service struct {
	st      *store
	scaler  stacksc.Scaler
	ingress IngressReader // nil when no ingress plugin can be reached
	forget  func(stack, service string)
	log     *slog.Logger
	now     func() time.Time
}

// NewService builds the service over a store and the stacks scaler. ingress, forget and log may be
// nil; forget tells the loop to drop what it remembers about a service the policy of which changed.
func NewService(st *store, scaler stacksc.Scaler, ingress IngressReader, forget func(stack, service string), log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{st: st, scaler: scaler, ingress: ingress, forget: forget, log: log, now: time.Now}
}

// release gives the service's proxy routes back to a single replica and makes the loop forget its
// registration. Once the autoscaler stops watching a service nothing re-attaches a recreated
// replica to the shared name, so leaving the routes on it would end in a proxy with no member.
// Failure is logged, not returned: the policy change has already been made.
func (s *Service) release(ctx context.Context, userID, envID, stack, service string) {
	if s.forget != nil {
		s.forget(stack, service)
	}
	if s.ingress == nil {
		return
	}
	err := s.ingress.ReleaseUpstream(ctx, userID, envID, stack, service)
	if err != nil && !errors.Is(err, ErrNoIngress) && !errors.Is(err, ErrIngressNotReady) {
		s.log.Warn("autoscaler: releasing the proxy routes of a service failed", "stack", stack, "service", service, "error", err)
	}
}

// View returns every service of the stack with its policy.
func (s *Service) View(ctx context.Context, stack string) (*StackView, error) {
	info, err := s.scaler.Describe(ctx, stack)
	if err != nil {
		return nil, fmt.Errorf("reading the stack: %w", err)
	}
	if info == nil {
		return nil, ErrStackUnknown
	}
	recs, err := s.st.forStack(ctx, stack)
	if err != nil {
		return nil, err
	}
	byService := map[string]Record{}
	for _, r := range recs {
		byService[r.Service] = r
	}
	out := &StackView{Stack: info.Name, EnvironmentID: info.EnvironmentID, Services: make([]ServiceView, 0, len(info.Services))}
	for _, sv := range info.Services {
		v := ServiceView{Name: sv.Name, Refusal: sv.Refusal,
			Policy: Policy{StackName: info.Name, Service: sv.Name, MinReplicas: 1, MaxReplicas: 1,
				ScaleUpCooldownSec: DefaultUpCooldownSec, ScaleDownCooldownSec: DefaultDownCooldownSec}}
		if r, ok := byService[sv.Name]; ok {
			v.Policy, v.Configured, v.LastScaledAt, v.LastDecision, v.IngressError = r.Policy, true, r.LastScaledAt, r.LastDecision, r.IngressError
			v.IngressNotice = r.IngressNotice
		}
		out.Services = append(out.Services, v)
	}
	return out, nil
}

// Set validates and saves one service's policy. Enabling a policy for a service that cannot run as
// replicas is refused with the reason; turning one off is always allowed. userID is who saved it:
// the loop calls the ingress plugin as that operator.
func (s *Service) Set(ctx context.Context, userID string, p Policy) (*Record, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	info, err := s.scaler.Describe(ctx, p.StackName)
	if err != nil {
		return nil, fmt.Errorf("reading the stack: %w", err)
	}
	if info == nil {
		return nil, ErrStackUnknown
	}
	sv, ok := serviceOf(info, p.Service)
	if !ok {
		return nil, ErrStackUnknown
	}
	if p.Enabled && sv.Refusal != "" {
		return nil, &stacksc.NotScalableError{Service: p.Service, Reason: sv.Refusal}
	}
	if err := s.st.upsert(ctx, p, info.EnvironmentID, userID, s.now()); err != nil {
		return nil, err
	}
	rec, err := s.st.get(ctx, p.StackName, p.Service)
	if err != nil {
		return nil, err
	}
	if !p.Enabled {
		s.release(ctx, userID, info.EnvironmentID, p.StackName, p.Service)
	} else if s.forget != nil {
		// A policy saved on may be new, or on again after being off: register the replicas afresh.
		s.forget(p.StackName, p.Service)
	}
	return &rec, nil
}

// Remove deletes one service's policy and gives its proxy routes back to a single replica.
func (s *Service) Remove(ctx context.Context, userID, stack, service string) error {
	rec, err := s.st.get(ctx, stack, service)
	if err != nil {
		return err
	}
	if err := s.st.remove(ctx, stack, service); err != nil {
		return err
	}
	s.release(ctx, userID, rec.EnvironmentID, stack, service)
	return nil
}

// logSaved is the one-line record of a saved policy, with no values an operator could not see.
func logSaved(log *slog.Logger, r *Record) {
	log.Info("autoscaler: policy saved", "stack", r.StackName, "service", r.Service, "enabled", r.Enabled,
		"min", r.MinReplicas, "max", r.MaxReplicas)
}
