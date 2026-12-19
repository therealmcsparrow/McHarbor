// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"testing"
)

func TestSwitchEntersOnceAndReportsAnEarlierMaintenance(t *testing.T) {
	f := newFixture(t)
	sw := NewSwitch(f.svc)
	ctx := context.Background()

	entered, err := sw.Enter(ctx, "env-1", "environment migration", "alice")
	if err != nil || !entered {
		t.Fatalf("first Enter = %v, %v; want true, nil", entered, err)
	}
	if st := f.state(t, "env-1"); st == nil || st.Reason != "environment migration" {
		t.Fatalf("env-1 is not in maintenance after Enter: %+v", st)
	}
	again, err := sw.Enter(ctx, "env-1", "second", "alice")
	if err != nil || again {
		t.Fatalf("Enter on an active maintenance = %v, %v; want false, nil", again, err)
	}
	if st := f.state(t, "env-1"); st.Reason != "environment migration" {
		t.Fatalf("a second Enter changed the reason to %q", st.Reason)
	}
	if err := sw.Exit(ctx, "env-1", "alice"); err != nil {
		t.Fatal(err)
	}
	if st := f.state(t, "env-1"); st != nil {
		t.Fatalf("env-1 is still in maintenance after Exit: %+v", st)
	}
	if err := sw.Exit(ctx, "env-1", "alice"); err != nil {
		t.Fatalf("Exit on an inactive environment = %v; want nil", err)
	}
}
