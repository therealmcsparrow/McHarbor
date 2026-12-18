// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"testing"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

func TestASleepingStacksPolicyPausesAndWakingRestoresTheMinimum(t *testing.T) {
	g := newRig(t, 4)
	g.policy(t, func(p *Policy) { p.MinReplicas, p.MaxReplicas = 2, 8 })
	g.policy(t, func(p *Policy) { p.Service = "worker"; p.Enabled = false })
	ctx := context.Background()

	g.engine.OnSlept(ctx, stacksc.Power{StackName: "shop", EnvironmentID: "env1"})
	rec, err := g.st.get(ctx, "shop", "web")
	if err != nil || rec.LastDecision != DecisionPausedAsleep {
		t.Fatalf("decision after sleep = %q, %v", rec.LastDecision, err)
	}
	// While asleep no replica runs; the pause stays on the policy and nothing is started.
	g.setReplicas(0)
	g.tick()
	if rec, err := g.st.get(ctx, "shop", "web"); err != nil || rec.LastDecision != DecisionPausedAsleep || len(g.scaler.scales) != 0 {
		t.Fatalf("decision while asleep = %q (%v), scales %+v", rec.LastDecision, err, g.scaler.scales)
	}

	// The wake starts the four stopped replicas; the autoscaler puts the service back at its minimum.
	g.setReplicas(4)
	g.engine.OnWoke(ctx, stacksc.Power{StackName: "shop", EnvironmentID: "env1"})
	if len(g.scaler.scales) != 1 {
		t.Fatalf("scales after wake = %+v, want one, for the enabled policy only", g.scaler.scales)
	}
	s := g.scaler.scales[0]
	if s.Service != "web" || s.Replicas != 2 || s.Actor != actor {
		t.Fatalf("scale after wake = %+v", s)
	}
	if rec, err := g.st.get(ctx, "shop", "web"); err != nil || rec.LastDecision == DecisionPausedAsleep {
		t.Fatalf("the pause outlived the wake (%v)", err)
	}
}

func TestRestoringTheMinimumWaitsOutABusyStack(t *testing.T) {
	prev := wokeRetry
	wokeRetry = 5 * time.Millisecond
	t.Cleanup(func() { wokeRetry = prev })
	g := newRig(t, 3)
	g.policy(t, func(p *Policy) { p.MinReplicas = 1 })
	busy := 2
	g.scaler.hook = func() error {
		if busy > 0 {
			busy--
			return stacksc.ErrScaleBusy
		}
		return nil
	}
	g.engine.OnWoke(context.Background(), stacksc.Power{StackName: "shop", EnvironmentID: "env1"})
	if len(g.scaler.scales) != 3 || g.scaler.scales[2].Replicas != 1 {
		t.Fatalf("scales = %+v, want two busy tries then the minimum", g.scaler.scales)
	}
}
