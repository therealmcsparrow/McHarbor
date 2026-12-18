// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"errors"
	"testing"
	"time"
)

func basePolicy() Policy {
	return Policy{StackName: "shop", Service: "web", Enabled: true, MinReplicas: 1, MaxReplicas: 5,
		CPUTarget: 70, MemoryTarget: 80, RPSTarget: 100, ScaleUpCooldownSec: 60, ScaleDownCooldownSec: 300}
}

func TestPolicyValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Policy)
		ok     bool
	}{
		{"valid", func(*Policy) {}, true},
		{"min above max", func(p *Policy) { p.MinReplicas, p.MaxReplicas = 4, 3 }, false},
		{"min zero", func(p *Policy) { p.MinReplicas = 0 }, false},
		{"max over the limit", func(p *Policy) { p.MaxReplicas = MaxReplicasLimit + 1 }, false},
		{"negative cpu", func(p *Policy) { p.CPUTarget = -1 }, false},
		{"memory over 100", func(p *Policy) { p.MemoryTarget = 101 }, false},
		{"rps over limit", func(p *Policy) { p.RPSTarget = MaxRPSTarget + 1 }, false},
		{"cooldown too short", func(p *Policy) { p.ScaleUpCooldownSec = 1 }, false},
		{"cooldown too long", func(p *Policy) { p.ScaleDownCooldownSec = MaxCooldownSeconds + 1 }, false},
		{"enabled with no target", func(p *Policy) { p.CPUTarget, p.MemoryTarget, p.RPSTarget = 0, 0, 0 }, false},
		{"disabled with no target", func(p *Policy) { p.Enabled, p.CPUTarget, p.MemoryTarget, p.RPSTarget = false, 0, 0, 0 }, true},
		{"cpu only", func(p *Policy) { p.MemoryTarget, p.RPSTarget = 0, 0 }, true},
		{"no stack", func(p *Policy) { p.StackName = "" }, false},
	}
	for _, c := range cases {
		p := basePolicy()
		c.mutate(&p)
		err := p.Validate()
		if c.ok && err != nil {
			t.Errorf("%s: unexpected %v", c.name, err)
		}
		if !c.ok && !errors.Is(err, ErrPolicyInvalid) {
			t.Errorf("%s: err = %v, want ErrPolicyInvalid", c.name, err)
		}
	}
}

func TestPolicyDefaultsCooldownsWhenOmitted(t *testing.T) {
	p := basePolicy()
	p.ScaleUpCooldownSec, p.ScaleDownCooldownSec = 0, 0
	if err := p.Validate(); err != nil || p.ScaleUpCooldownSec != DefaultUpCooldownSec || p.ScaleDownCooldownSec != DefaultDownCooldownSec {
		t.Fatalf("p = %+v, err %v", p, err)
	}
}

var t0 = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func obs(replicas int) Observation {
	return Observation{Replicas: replicas, Now: t0, LastScaled: t0.Add(-time.Hour)}
}

func withCPU(o Observation, v float64) Observation { o.CPU, o.HasCPU = v, true; return o }
func withMem(o Observation, v float64) Observation { o.Memory, o.HasMemory = v, true; return o }
func withRPS(o Observation, v float64) Observation { o.RPS, o.HasRPS = v, true; return o }

func TestDecideScalesUpWhenAnyTargetIsExceeded(t *testing.T) {
	p := basePolicy()
	// CPU over target while memory and requests are fine.
	o := withRPS(withMem(withCPU(obs(2), 140), 10), 5)
	d := Decide(p, o)
	if d.Action != ActionUp || d.Desired != 4 {
		t.Fatalf("cpu 140 against 70 at 2 replicas: %+v, want up to 4", d)
	}
	// Only requests over target.
	o = withRPS(withMem(withCPU(obs(2), 10), 10), 300)
	if d := Decide(p, o); d.Action != ActionUp || d.Desired != 5 {
		t.Fatalf("rps 300 against 100 at 2 replicas: %+v, want up to 5 (capped at max)", d)
	}
	// Only memory over target.
	o = withRPS(withMem(withCPU(obs(1), 10), 95), 5)
	if d := Decide(p, o); d.Action != ActionUp || d.Desired != 2 {
		t.Fatalf("memory 95 against 80 at 1 replica: %+v, want up to 2", d)
	}
}

func TestDecideTakesTheLargestAsk(t *testing.T) {
	d := Decide(basePolicy(), withRPS(withMem(withCPU(obs(2), 100), 160), 150))
	// cpu asks ceil(2*100/70)=3, memory ceil(2*160/80)=4, requests ceil(2*150/100)=3.
	if d.Action != ActionUp || d.Desired != 4 {
		t.Fatalf("got %+v, want up to 4", d)
	}
}

func TestDecideScalesDownOnlyWhenEverySignalIsBelow(t *testing.T) {
	p := basePolicy()
	low := withRPS(withMem(withCPU(obs(4), 10), 10), 10)
	if d := Decide(p, low); d.Action != ActionDown || d.Desired != 1 {
		t.Fatalf("all low: %+v, want down to 1 (the minimum)", d)
	}
	// Requests still at the target keeps the stack where it is although CPU and memory are idle.
	busy := withRPS(withMem(withCPU(obs(4), 10), 10), 100)
	if d := Decide(p, busy); d.Action != ActionHold {
		t.Fatalf("one signal at target: %+v, want hold", d)
	}
	// A signal that cannot be read blocks a scale-down.
	blind := withMem(withCPU(obs(4), 10), 10)
	if d := Decide(p, blind); d.Action != ActionHold {
		t.Fatalf("rps unreadable: %+v, want hold", d)
	}
}

func TestDecideDoesNotScaleDownIntoImmediateScaleUp(t *testing.T) {
	p := basePolicy()
	p.MemoryTarget, p.RPSTarget = 0, 0
	// 3 replicas at 50% cpu: removing one would run the other two at 75%, over the 70 target.
	if d := Decide(p, withCPU(obs(3), 50)); d.Action != ActionHold {
		t.Fatalf("got %+v, want hold", d)
	}
	// At 40% the other two would run at 60%.
	if d := Decide(p, withCPU(obs(3), 40)); d.Action != ActionDown || d.Desired != 2 {
		t.Fatalf("got %+v, want down to 2", d)
	}
}

func TestDecideRespectsTheCooldowns(t *testing.T) {
	p := basePolicy()
	hot := withRPS(withMem(withCPU(obs(2), 140), 10), 5)
	hot.LastScaled = t0.Add(-30 * time.Second)
	if d := Decide(p, hot); d.Action != ActionHold || d.Reason != "scale-up cooldown" {
		t.Fatalf("up inside the cooldown: %+v", d)
	}
	hot.LastScaled = t0.Add(-61 * time.Second)
	if d := Decide(p, hot); d.Action != ActionUp {
		t.Fatalf("up after the cooldown: %+v", d)
	}
	cold := withRPS(withMem(withCPU(obs(4), 5), 5), 5)
	cold.LastScaled = t0.Add(-2 * time.Minute) // past the up cooldown, inside the down one
	if d := Decide(p, cold); d.Action != ActionHold || d.Reason != "scale-down cooldown" {
		t.Fatalf("down inside the cooldown: %+v", d)
	}
	cold.LastScaled = t0.Add(-301 * time.Second)
	if d := Decide(p, cold); d.Action != ActionDown {
		t.Fatalf("down after the cooldown: %+v", d)
	}
}

func TestDecideNeverLeavesTheBounds(t *testing.T) {
	p := basePolicy()
	p.MinReplicas, p.MaxReplicas = 2, 4
	// Huge load never goes past the maximum.
	if d := Decide(p, withCPU(obs(3), 5000)); d.Action != ActionUp || d.Desired != 4 {
		t.Fatalf("over max: %+v", d)
	}
	// Total idle never goes below the minimum.
	if d := Decide(p, withRPS(withMem(withCPU(obs(4), 0), 0), 0)); d.Action != ActionDown || d.Desired != 2 {
		t.Fatalf("under min: %+v", d)
	}
	// Already at the maximum under load holds.
	if d := Decide(p, withCPU(obs(4), 5000)); d.Action != ActionHold {
		t.Fatalf("at max under load: %+v", d)
	}
	// Outside the bounds (an operator scaled by hand, or the policy changed) is pulled back at once,
	// even inside a cooldown.
	below := obs(1)
	below.LastScaled = t0
	if d := Decide(p, below); d.Action != ActionUp || d.Desired != 2 {
		t.Fatalf("below min: %+v", d)
	}
	above := obs(9)
	above.LastScaled = t0
	if d := Decide(p, above); d.Action != ActionDown || d.Desired != 4 {
		t.Fatalf("above max: %+v", d)
	}
}

func TestDecideHoldsInsideTheToleranceBand(t *testing.T) {
	p := basePolicy()
	p.MemoryTarget, p.RPSTarget = 0, 0
	// 10% above 70 is 77: still inside the band, so no scale-up; 78 is outside it.
	for _, v := range []float64{63, 70, 77} {
		if d := Decide(p, withCPU(obs(2), v)); d.Action != ActionHold {
			t.Errorf("cpu %v inside the band: %+v, want hold", v, d)
		}
	}
	if d := Decide(p, withCPU(obs(2), 78)); d.Action != ActionUp {
		t.Errorf("cpu 78 outside the band: %+v, want up", d)
	}
	// A signal inside the band asks for the current count, which also blocks a scale-down that
	// another, idle signal would otherwise allow.
	p.MemoryTarget = 80
	if d := Decide(p, withMem(withCPU(obs(4), 66), 5)); d.Action != ActionHold {
		t.Errorf("cpu in the band, memory idle: %+v, want hold", d)
	}
	if d := Decide(p, withMem(withCPU(obs(4), 20), 5)); d.Action != ActionDown {
		t.Errorf("both well below: %+v, want down", d)
	}
}

func TestDecideHoldsWithNoReadings(t *testing.T) {
	if d := Decide(basePolicy(), obs(2)); d.Action != ActionHold {
		t.Fatalf("no readings: %+v", d)
	}
}
