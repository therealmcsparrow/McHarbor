// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"io"
	"log/slog"
	"testing"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
)

// TestWireInstallsTheServiceInEveryGateAndTickets: each governed module's setter
// receives this service, and change tickets are installed even with no ITSM emitter.
func TestWireInstallsTheServiceInEveryGateAndTickets(t *testing.T) {
	svc := NewService(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	var got []maintc.Gate
	set := func(g maintc.Gate) { got = append(got, g) }
	Wire(svc, nil, nil, nil, set, set, set)
	if len(got) != 3 {
		t.Fatalf("%d gates installed, want 3", len(got))
	}
	for _, g := range got {
		if g != maintc.Gate(svc) {
			t.Fatalf("a gate was installed with %T, want the maintenance service", g)
		}
	}
	if svc.tickets == nil || svc.authz == nil {
		t.Fatal("Wire must install the change tickets and the drain authorizer")
	}
	// No emitter: opening a ticket is a no-op, never a nil dereference.
	if err := svc.tickets.Open(context.Background(), Ticket{EnvironmentID: "env"}); err != nil {
		t.Fatalf("tickets without an emitter must do nothing, got %v", err)
	}
}
