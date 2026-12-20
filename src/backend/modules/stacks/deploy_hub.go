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

	// excl guards deploying, scaling and migrating: the deploys running compose per stack, the stacks
	// a scale holds and the stacks an environment migration holds. A scale and a migration also take
	// busy, so a deploy with a before-hook is refused meanwhile.
	excl      sync.Mutex
	deploying map[string]int
	scaling   map[string]bool
	migrating map[string]bool

	// runs holds the deploys this server runs or ran lately, by deploy id, for their live output
	// and cancel.
	runsMu sync.Mutex
	runs   map[string]*deployRun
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

// beginMigration takes the stack's busy flag for an environment migration and reports false while a
// deploy, scale, sleep, wake or another migration holds the stack. While it is held every deploy,
// scale, sleep and wake of the stack is refused, so nothing starts the old copy mid-copy.
func (h *DeployHub) beginMigration(stackID string) bool {
	if h == nil {
		return true
	}
	h.excl.Lock()
	defer h.excl.Unlock()
	if h.deploying[stackID] > 0 || h.scaling[stackID] || h.migrating[stackID] || !h.claim(stackID) {
		return false
	}
	if h.migrating == nil {
		h.migrating = map[string]bool{}
	}
	h.migrating[stackID] = true
	return true
}

// endMigration releases what beginMigration took; releasing a stack that is not held is a no-op.
func (h *DeployHub) endMigration(stackID string) {
	if h == nil {
		return
	}
	h.excl.Lock()
	defer h.excl.Unlock()
	if !h.migrating[stackID] {
		return
	}
	delete(h.migrating, stackID)
	h.release(stackID)
}

// isMigrating reports whether an environment migration holds the stack.
func (h *DeployHub) isMigrating(stackID string) bool {
	if h == nil {
		return false
	}
	h.excl.Lock()
	defer h.excl.Unlock()
	return h.migrating[stackID]
}

// beginDeploy records a deploy that is about to run compose and reports false while a scale or an
// environment migration of the same stack holds it. Deploys may overlap one another as before.
func (h *DeployHub) beginDeploy(stackID string) bool {
	if h == nil {
		return true
	}
	h.excl.Lock()
	defer h.excl.Unlock()
	if h.scaling[stackID] || h.migrating[stackID] {
		return false
	}
	if h.deploying == nil {
		h.deploying = map[string]int{}
	}
	h.deploying[stackID]++
	return true
}

func (h *DeployHub) endDeploy(stackID string) {
	if h == nil {
		return
	}
	h.excl.Lock()
	defer h.excl.Unlock()
	if h.deploying[stackID] <= 1 {
		delete(h.deploying, stackID)
		return
	}
	h.deploying[stackID]--
}

// beginScale takes the stack's busy flag, the one a deploy waiting on its before-hook holds, and
// reports false while any deploy runs or waits, or another scale does.
func (h *DeployHub) beginScale(stackID string) bool {
	if h == nil {
		return true
	}
	h.excl.Lock()
	defer h.excl.Unlock()
	if h.deploying[stackID] > 0 || !h.claim(stackID) {
		return false
	}
	if h.scaling == nil {
		h.scaling = map[string]bool{}
	}
	h.scaling[stackID] = true
	return true
}

func (h *DeployHub) endScale(stackID string) {
	if h == nil {
		return
	}
	h.excl.Lock()
	defer h.excl.Unlock()
	delete(h.scaling, stackID)
	h.release(stackID)
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithDeployHub makes the Service take part in the hub's events, hooks and busy flags.
func WithDeployHub(h *DeployHub) ServiceOption { return func(s *Service) { s.hub = h } }
