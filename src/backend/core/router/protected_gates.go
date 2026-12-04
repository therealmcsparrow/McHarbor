// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"errors"
	"fmt"
	"net/http"
)

// Phase names a fixed point in the protected chain where a module may add a gate. The
// host owns the chain's shape; a module only chooses one of these points.
type Phase int

const (
	// PhaseAfterSession runs right after the session or API key is resolved and before the
	// self-guard: a gate on the account's own state, such as owed MFA enrolment.
	PhaseAfterSession Phase = iota + 1
	// PhaseBeforeAudit runs after API-key usage telemetry and just inside the audit
	// fallback's caller, so a request it holds is audited by the gate, not as the action.
	PhaseBeforeAudit
	// PhaseNodeState runs on every /api request, public and plugin routes included, after
	// the maintenance pause and before the demo guard and any authentication: a gate on
	// this node's own state, such as an active/passive standby.
	PhaseNodeState
)

// String names the phase for errors and the chain listing.
func (p Phase) String() string {
	switch p {
	case PhaseAfterSession:
		return "after-session"
	case PhaseBeforeAudit:
		return "before-audit"
	case PhaseNodeState:
		return "node-state"
	default:
		return fmt.Sprintf("phase(%d)", int(p))
	}
}

// ProtectedGate is one middleware a module contributes to the protected chain.
type ProtectedGate struct {
	// Name identifies the gate in the chain listing and in errors; unique per chain.
	Name string
	// Phase is where the gate runs; gates in one phase run in registration order.
	Phase Phase
	// Middleware is the gate itself.
	Middleware func(http.Handler) http.Handler
	// HostRoutesOnly keeps the gate off plugin-contributed protected routes, which take
	// the same chain otherwise. The zero value applies the gate to both.
	HostRoutesOnly bool
}

// Errors UseProtected returns; each names the refused gate.
var (
	ErrGateNoName        = errors.New("router: protected gate has no name")
	ErrGateNoMiddleware  = errors.New("router: protected gate has no middleware")
	ErrGateUnknownPhase  = errors.New("router: protected gate names an unknown phase")
	ErrGateDuplicate     = errors.New("router: protected gate name already registered")
	ErrGateAfterBuilding = errors.New("router: protected gate registered after the router was built")
)

// UseProtected adds g to the protected chain router.New builds. A gate registered after
// router.New would never run, so that is refused rather than silently dropped.
func (a *AppDeps) UseProtected(g ProtectedGate) error {
	switch {
	case g.Name == "":
		return ErrGateNoName
	case g.Middleware == nil:
		return fmt.Errorf("%w: %s", ErrGateNoMiddleware, g.Name)
	case g.Phase != PhaseAfterSession && g.Phase != PhaseBeforeAudit && g.Phase != PhaseNodeState:
		return fmt.Errorf("%w: %s (%s)", ErrGateUnknownPhase, g.Name, g.Phase)
	case a.Root != nil:
		return fmt.Errorf("%w: %s", ErrGateAfterBuilding, g.Name)
	}
	for _, existing := range a.protectedGates {
		if existing.Name == g.Name {
			return fmt.Errorf("%w: %s", ErrGateDuplicate, g.Name)
		}
	}
	a.protectedGates = append(a.protectedGates, g)
	return nil
}

// namedMiddleware is one link of a built chain, named so tests can read the order.
type namedMiddleware struct {
	name string
	mw   func(http.Handler) http.Handler
}

// contributedGates returns the gates registered at phase, in registration order; plugin
// selects the plugin-route chain, which skips HostRoutesOnly gates.
func (a *AppDeps) contributedGates(phase Phase, plugin bool) []namedMiddleware {
	var out []namedMiddleware
	for _, g := range a.protectedGates {
		if g.Phase != phase || (plugin && g.HostRoutesOnly) {
			continue
		}
		out = append(out, namedMiddleware{name: g.Name, mw: g.Middleware})
	}
	return out
}

// ProtectedGates lists the contributed gates in registration order, for the modules'
// wiring tests and diagnostics; the copy cannot change the chain.
func (a *AppDeps) ProtectedGates() []ProtectedGate {
	return append([]ProtectedGate(nil), a.protectedGates...)
}
