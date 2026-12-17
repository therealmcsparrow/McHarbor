// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// DeployHub is what the stacks Services of one process share, so a deploy through any of them
// fires the same events, runs the same hooks and sees the same busy flags: the bus the deploy
// events go to, the runner hooks run through, the audit log a refusal is written to, and the
// stacks whose before-hook is running. The composition root builds one and passes it to every
// NewService through WithDeployHub, the module's own service included. A Service built without
// one deploys with no hooks and publishes nothing, which is what a unit test wants and a
// composition-root call site must not do by accident.
type DeployHub struct {
	mu      sync.RWMutex
	bus     *hooks.Bus
	runner  wfc.Runner
	auditor *audit.Logger
	busy    sync.Map
}

// NewDeployHub returns an empty hub: no bus, no runner (so hooks are unavailable), no audit log.
func NewDeployHub() *DeployHub { return &DeployHub{} }

// Attach sets what the hub publishes to, runs hooks through and audits to; nil leaves a part as
// it was, so the pieces can arrive from different modules at different times.
func (h *DeployHub) Attach(bus *hooks.Bus, runner wfc.Runner, auditor *audit.Logger) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if bus != nil {
		h.bus = bus
	}
	if runner != nil {
		h.runner = runner
	}
	if auditor != nil {
		h.auditor = auditor
	}
}

// SetRunner replaces the hook runner for every Service on the hub; nil makes hooks unavailable
// to all of them.
func (h *DeployHub) SetRunner(r wfc.Runner) {
	h.mu.Lock()
	h.runner = r
	h.mu.Unlock()
}

// SetAuditor replaces the audit log refusals are written to.
func (h *DeployHub) SetAuditor(a *audit.Logger) {
	h.mu.Lock()
	h.auditor = a
	h.mu.Unlock()
}

// Bus returns the deploy event bus, or nil.
func (h *DeployHub) Bus() *hooks.Bus {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.bus
}

// Runner returns the hook runner, or nil when hooks are unavailable.
func (h *DeployHub) Runner() wfc.Runner {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.runner
}

// Auditor returns the audit log, or nil.
func (h *DeployHub) Auditor() *audit.Logger {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.auditor
}

// claim marks a stack as waiting on its before-hook and reports whether it was free. A hub-less
// Service has no hooks to wait on, so it always gets the claim.
func (h *DeployHub) claim(stackID string) bool {
	if h == nil {
		return true
	}
	_, busy := h.busy.LoadOrStore(stackID, true)
	return !busy
}

func (h *DeployHub) release(stackID string) {
	if h != nil {
		h.busy.Delete(stackID)
	}
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithDeployHub makes the Service take part in the hub's events, hooks and busy flags.
func WithDeployHub(h *DeployHub) ServiceOption { return func(s *Service) { s.hub = h } }
