// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"errors"
	"net/http"
	"slices"
	"testing"
)

func passThrough(next http.Handler) http.Handler { return next }

func chainNames(links []namedMiddleware) []string {
	out := make([]string, len(links))
	for i, l := range links {
		out[i] = l.name
	}
	return out
}

// TestProtectedChainNamesTheOrderBeforePhases pins the chain router.New built before the
// gates became contributions: api-key, session, mfa, self-guard, usage, approval, fallback.
func TestProtectedChainNamesTheOrderBeforePhases(t *testing.T) {
	app := minimalAppDeps(t)
	for _, g := range []ProtectedGate{
		{Name: "approval", Phase: PhaseBeforeAudit, Middleware: passThrough, HostRoutesOnly: true},
		{Name: "mfa-enrollment", Phase: PhaseAfterSession, Middleware: passThrough},
	} {
		if err := app.UseProtected(g); err != nil {
			t.Fatalf("UseProtected(%s): %v", g.Name, err)
		}
	}
	host := chainNames(protectedChain(app, false))
	if want := []string{"api-key", "session", "mfa-enrollment", "self-guard", "api-key-usage", "approval", "audit-fallback"}; !slices.Equal(host, want) {
		t.Fatalf("host chain = %v, want %v", host, want)
	}
	plugin := chainNames(protectedChain(app, true))
	if want := []string{"api-key", "session", "mfa-enrollment", "self-guard", "api-key-usage", "audit-fallback"}; !slices.Equal(plugin, want) {
		t.Fatalf("plugin chain = %v, want %v", plugin, want)
	}
}

// TestProtectedChainWithNoGates is the absence case: no module contributed, the host chain
// is the five core links and nothing panics.
func TestProtectedChainWithNoGates(t *testing.T) {
	got := chainNames(protectedChain(minimalAppDeps(t), false))
	if want := []string{"api-key", "session", "self-guard", "api-key-usage", "audit-fallback"}; !slices.Equal(got, want) {
		t.Fatalf("chain = %v, want %v", got, want)
	}
}

// TestProtectedGatesKeepRegistrationOrderWithinAPhase checks two gates in one phase run in
// the order they were added, whatever order the phases were registered in.
func TestProtectedGatesKeepRegistrationOrderWithinAPhase(t *testing.T) {
	app := minimalAppDeps(t)
	for _, name := range []string{"b-late", "a-early"} {
		if err := app.UseProtected(ProtectedGate{Name: name, Phase: PhaseAfterSession, Middleware: passThrough}); err != nil {
			t.Fatal(err)
		}
	}
	got := chainNames(app.contributedGates(PhaseAfterSession, false))
	if !slices.Equal(got, []string{"b-late", "a-early"}) {
		t.Fatalf("phase order = %v", got)
	}
}

// TestUseProtectedRefusesBadGates names each refusal, including a gate added after the
// router was built, which would otherwise never run.
func TestUseProtectedRefusesBadGates(t *testing.T) {
	app := minimalAppDeps(t)
	if err := app.UseProtected(ProtectedGate{Name: "dup", Phase: PhaseBeforeAudit, Middleware: passThrough}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		gate ProtectedGate
		want error
	}{
		{ProtectedGate{Phase: PhaseAfterSession, Middleware: passThrough}, ErrGateNoName},
		{ProtectedGate{Name: "x", Phase: PhaseAfterSession}, ErrGateNoMiddleware},
		{ProtectedGate{Name: "x", Middleware: passThrough}, ErrGateUnknownPhase},
		{ProtectedGate{Name: "dup", Phase: PhaseAfterSession, Middleware: passThrough}, ErrGateDuplicate},
	}
	for _, c := range cases {
		if err := app.UseProtected(c.gate); !errors.Is(err, c.want) {
			t.Errorf("UseProtected(%+v) = %v, want %v", c.gate.Name, err, c.want)
		}
	}
	New(app)
	if err := app.UseProtected(ProtectedGate{Name: "late", Phase: PhaseAfterSession, Middleware: passThrough}); !errors.Is(err, ErrGateAfterBuilding) {
		t.Fatalf("late gate = %v, want ErrGateAfterBuilding", err)
	}
}
