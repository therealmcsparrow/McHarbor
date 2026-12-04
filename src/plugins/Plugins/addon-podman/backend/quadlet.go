// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
)

// Quadlet errors, each mapped to its own i18n code by the handler.
var (
	ErrQuadletsNeedAgent   = errors.New("podman: quadlets need an agent environment")
	ErrQuadletsUnsupported = errors.New("podman: the agent host cannot run quadlets")
	ErrQuadletNotFound     = errors.New("podman: quadlet not found")
	ErrQuadletFailed       = errors.New("podman: the quadlet operation failed")
	ErrQuadletShadowsUnit  = errors.New("podman: the quadlet's service already exists on the host")
)

// quadletActions is the closed set of service verbs the plugin forwards.
var quadletActions = map[string]bool{"start": true, "stop": true}

// QuadletUnit is one unit file on the agent host and the state of its service.
type QuadletUnit struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Service     string `json:"service"`
	Size        int64  `json:"size"`
	ModTime     string `json:"modTime,omitempty"`
	ActiveState string `json:"activeState,omitempty"`
}

// QuadletList is the quadlet view. Available false carries the i18n code of why, so the
// page can explain instead of erroring.
type QuadletList struct {
	Available bool          `json:"available"`
	Reason    string        `json:"reason,omitempty"`
	Rootless  bool          `json:"rootless"`
	Units     []QuadletUnit `json:"units"`
}

// quadletCaller is the resolver's agent half; a resolver without it serves no quadlets.
type quadletCaller interface {
	Quadlet(ctx context.Context, envID string, req podmanWire) (podmanWire, error)
}

// Quadlet sends one quadlet_request. A socket environment has no host file system to write
// to, so only an agent environment gets this far.
func (p *poolResolver) Quadlet(ctx context.Context, envID string, req podmanWire) (podmanWire, error) {
	if p == nil || p.pool == nil {
		return podmanWire{}, ErrNoPool
	}
	if !p.pool.IsAgentEnv(envID) {
		return podmanWire{}, ErrQuadletsNeedAgent
	}
	if p.rpc == nil {
		return podmanWire{}, ErrAgentTransport
	}
	reply, err := callAgent(ctx, p.rpc, envID, msgQuadletRequest, req)
	if err == nil || !errors.Is(err, ErrAgentRefused) {
		return reply, err
	}
	switch reply.ErrorCode {
	case agentErrUnsupported:
		return reply, fmt.Errorf("%w: %w", ErrQuadletsUnsupported, err)
	case agentErrNotFound:
		return reply, fmt.Errorf("%w: %w", ErrQuadletNotFound, err)
	case agentErrInvalid:
		return reply, fmt.Errorf("%w: %w", ErrInvalidQuadlet, err)
	case agentErrShadowsUnit:
		return reply, fmt.Errorf("%w: %w", ErrQuadletShadowsUnit, err)
	}
	return reply, fmt.Errorf("%w: %w", ErrQuadletFailed, err)
}

func (s *Service) quadlet(ctx context.Context, envID string, req podmanWire) (podmanWire, error) {
	if s == nil || s.eng == nil {
		return podmanWire{}, ErrNoPool
	}
	qc, ok := s.eng.(quadletCaller)
	if !ok {
		return podmanWire{}, ErrQuadletsNeedAgent
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return qc.Quadlet(ctx, envID, req)
}

// quadletRefusalCode names the states an operator fixes by choosing another environment or
// updating the agent, as opposed to failures worth a log line.
func quadletRefusalCode(err error) (string, bool) {
	if code, ok := refusalCode(err); ok {
		return code, true
	}
	if errors.Is(err, ErrQuadletsNeedAgent) {
		return "podman.quadlets_need_agent", true
	}
	if errors.Is(err, ErrQuadletsUnsupported) {
		return "podman.quadlets_unsupported", true
	}
	return "", false
}

// Quadlets lists the unit files on envID's agent host.
func (s *Service) Quadlets(ctx context.Context, envID string) (QuadletList, error) {
	reply, err := s.quadlet(ctx, envID, podmanWire{Operation: "list"})
	if err != nil {
		if code, ok := quadletRefusalCode(err); ok {
			return QuadletList{Reason: code, Units: []QuadletUnit{}}, nil
		}
		return QuadletList{}, err
	}
	out := QuadletList{Available: true, Rootless: reply.Rootless, Units: make([]QuadletUnit, 0, len(reply.Units))}
	for _, u := range reply.Units {
		out.Units = append(out.Units, QuadletUnit{
			Name: u.Name, Kind: quadletKind(u.Name), Service: u.Service, Size: u.Size,
			ModTime: u.ModTime, ActiveState: u.ActiveState,
		})
	}
	return out, nil
}

// QuadletNames lists the unit file names on envID's agent host for the dependency check.
// Unlike Quadlets it returns a refusal as an error: a write must not go on without the list.
func (s *Service) QuadletNames(ctx context.Context, envID string) ([]string, error) {
	reply, err := s.quadlet(ctx, envID, podmanWire{Operation: "list"})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(reply.Units))
	for _, u := range reply.Units {
		names = append(names, u.Name)
	}
	return names, nil
}

// QuadletContent reads one unit file.
func (s *Service) QuadletContent(ctx context.Context, envID, name string) (string, error) {
	if !validQuadletName(name) {
		return "", ErrInvalidQuadletName
	}
	reply, err := s.quadlet(ctx, envID, podmanWire{Operation: "read", Name: name})
	if err != nil {
		return "", err
	}
	return reply.Content, nil
}

// WriteQuadlet replaces one unit file and reloads systemd so the generator sees it. The
// caller has already run the host-access guard; allowShadow, set only for a holder of
// host_self.manage, lets the agent replace a host unit of the same service name.
func (s *Service) WriteQuadlet(ctx context.Context, envID, name, content string, allowShadow bool) error {
	if !validQuadletName(name) {
		return ErrInvalidQuadletName
	}
	req := podmanWire{Operation: "write", Name: name, Content: content, AllowShadow: allowShadow}
	if _, err := s.quadlet(ctx, envID, req); err != nil {
		return err
	}
	_, err := s.quadlet(ctx, envID, podmanWire{Operation: "reload"})
	return err
}

// RemoveQuadlet stops the unit's service, removes the file and reloads systemd. The stop is
// best effort: a service that never started, or a unit the generator rejected, has nothing
// to stop, and that must not keep its file in place.
func (s *Service) RemoveQuadlet(ctx context.Context, envID, name string) (stopErr, err error) {
	if !validQuadletName(name) {
		return nil, ErrInvalidQuadletName
	}
	if _, stopErr = s.quadlet(ctx, envID, podmanWire{Operation: "stop", Name: name}); stopErr != nil {
		if _, ok := quadletRefusalCode(stopErr); ok {
			return nil, stopErr
		}
	}
	if _, err := s.quadlet(ctx, envID, podmanWire{Operation: "remove", Name: name}); err != nil {
		return stopErr, err
	}
	_, err = s.quadlet(ctx, envID, podmanWire{Operation: "reload"})
	return stopErr, err
}

// QuadletAction starts or stops the unit's service; systemd queues it and answers at once.
func (s *Service) QuadletAction(ctx context.Context, envID, name, action string) error {
	if !validQuadletName(name) {
		return ErrInvalidQuadletName
	}
	if !quadletActions[action] {
		return ErrInvalidAction
	}
	_, err := s.quadlet(ctx, envID, podmanWire{Operation: action, Name: name})
	return err
}
