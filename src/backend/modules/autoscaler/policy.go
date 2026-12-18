// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package autoscaler keeps the replica count of a compose service between a minimum and a maximum
// by CPU, memory and request rate, scaling through the stacks contract. It is off for every
// service until an operator sets a policy, and only the cluster leader acts.
package autoscaler

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Bounds of a policy.
const (
	MaxReplicasLimit       = 50
	MaxCPUTarget           = 1000.0
	MaxMemoryTarget        = 100.0
	MaxRPSTarget           = 1_000_000.0
	MinCooldownSeconds     = 10
	MaxCooldownSeconds     = 86400
	DefaultUpCooldownSec   = 60
	DefaultDownCooldownSec = 300
)

// ErrPolicyInvalid is returned for a policy that fails validation; the wrapped text names the field.
var ErrPolicyInvalid = errors.New("autoscaler: the policy is not valid")

// Policy is what an operator sets for one service of a stack. A target of 0 leaves that signal
// out. CPUTarget is Docker's figure per replica, where 100 is one fully used core; MemoryTarget is
// a percentage of the container's memory limit; RPSTarget is requests per second per replica.
type Policy struct {
	StackName            string  `json:"stackName"`
	Service              string  `json:"service"`
	Enabled              bool    `json:"enabled"`
	MinReplicas          int     `json:"minReplicas"`
	MaxReplicas          int     `json:"maxReplicas"`
	CPUTarget            float64 `json:"cpuTarget"`
	MemoryTarget         float64 `json:"memoryTarget"`
	RPSTarget            float64 `json:"rpsTarget"`
	ScaleUpCooldownSec   int     `json:"scaleUpCooldownSeconds"`
	ScaleDownCooldownSec int     `json:"scaleDownCooldownSeconds"`
}

// Validate normalises the cooldowns and rejects an inconsistent policy. A disabled policy may
// carry no target, so an operator can save bounds first; an enabled one needs at least one.
func (p *Policy) Validate() error {
	if p.ScaleUpCooldownSec == 0 {
		p.ScaleUpCooldownSec = DefaultUpCooldownSec
	}
	if p.ScaleDownCooldownSec == 0 {
		p.ScaleDownCooldownSec = DefaultDownCooldownSec
	}
	switch {
	case p.StackName == "" || p.Service == "":
		return fmt.Errorf("%w: a stack and a service are required", ErrPolicyInvalid)
	case p.MinReplicas < 1:
		return fmt.Errorf("%w: minReplicas must be at least 1", ErrPolicyInvalid)
	case p.MaxReplicas < p.MinReplicas:
		return fmt.Errorf("%w: maxReplicas must not be below minReplicas", ErrPolicyInvalid)
	case p.MaxReplicas > MaxReplicasLimit:
		return fmt.Errorf("%w: maxReplicas must be at most %d", ErrPolicyInvalid, MaxReplicasLimit)
	case !inRange(p.CPUTarget, MaxCPUTarget):
		return fmt.Errorf("%w: cpuTarget must be between 0 and %.0f", ErrPolicyInvalid, MaxCPUTarget)
	case !inRange(p.MemoryTarget, MaxMemoryTarget):
		return fmt.Errorf("%w: memoryTarget must be between 0 and %.0f", ErrPolicyInvalid, MaxMemoryTarget)
	case !inRange(p.RPSTarget, MaxRPSTarget):
		return fmt.Errorf("%w: rpsTarget must be between 0 and %.0f", ErrPolicyInvalid, MaxRPSTarget)
	case p.ScaleUpCooldownSec < MinCooldownSeconds || p.ScaleUpCooldownSec > MaxCooldownSeconds:
		return fmt.Errorf("%w: scaleUpCooldownSeconds must be between %d and %d", ErrPolicyInvalid, MinCooldownSeconds, MaxCooldownSeconds)
	case p.ScaleDownCooldownSec < MinCooldownSeconds || p.ScaleDownCooldownSec > MaxCooldownSeconds:
		return fmt.Errorf("%w: scaleDownCooldownSeconds must be between %d and %d", ErrPolicyInvalid, MinCooldownSeconds, MaxCooldownSeconds)
	case p.Enabled && p.CPUTarget == 0 && p.MemoryTarget == 0 && p.RPSTarget == 0:
		return fmt.Errorf("%w: an enabled policy needs a cpu, memory or request-rate target", ErrPolicyInvalid)
	}
	return nil
}

func inRange(v, hi float64) bool { return !math.IsNaN(v) && v >= 0 && v <= hi }

// Observation is what the loop measured for one service at one moment. A Has flag is false when
// the signal could not be read, which is different from reading zero.
type Observation struct {
	Replicas   int
	CPU        float64
	HasCPU     bool
	Memory     float64
	HasMemory  bool
	RPS        float64 // requests per second per replica
	HasRPS     bool
	LastScaled time.Time
	Now        time.Time
}

// Decision kinds.
const (
	ActionHold = "hold"
	ActionUp   = "up"
	ActionDown = "down"
)

// Decision is what the policy says to do now. Reason is a short fact for the history: the signal
// that drove it, or why nothing happened.
type Decision struct {
	Action  string
	Desired int
	Reason  string
}

// Tolerance is the band around a target, as a fraction of it, inside which a signal asks for no change.
const Tolerance = 0.10

// Decide applies the policy to an observation. The rules, in order:
//  1. Outside the bounds, go to the nearest bound at once, whatever the cooldown.
//  2. For every signal with a target and a reading, the replicas it asks for are
//     ceil(replicas * value / target), or the current count when the value is within Tolerance of
//     the target. Scale up when any signal asks for more than the current count, to the largest
//     ask, after the scale-up cooldown.
//  3. Scale down only when every configured signal has a reading and none asks for the current
//     count or more, to the largest ask, after the scale-down cooldown. A signal that cannot be
//     read therefore blocks a scale-down but never a scale-up.
//  4. The answer is always inside [MinReplicas, MaxReplicas].
func Decide(p Policy, o Observation) Decision {
	if o.Replicas < p.MinReplicas {
		return Decision{ActionUp, p.MinReplicas, fmt.Sprintf("replicas %d are below the minimum %d", o.Replicas, p.MinReplicas)}
	}
	if o.Replicas > p.MaxReplicas {
		return Decision{ActionDown, p.MaxReplicas, fmt.Sprintf("replicas %d are above the maximum %d", o.Replicas, p.MaxReplicas)}
	}
	want, driver, missing, asked := 0, "", false, false
	ask := func(name string, has bool, value, target float64, unit string) {
		if target <= 0 {
			return
		}
		if !has {
			missing = true
			return
		}
		asked = true
		n := int(math.Ceil(float64(o.Replicas) * value / target))
		// Within the band around the target the signal asks for no change, so a reading that
		// wobbles around the target does not scale the service back and forth.
		if math.Abs(value/target-1) <= Tolerance+1e-9 {
			n = o.Replicas
		}
		if n > want {
			want, driver = n, fmt.Sprintf("%s %.0f%s against a target of %.0f%s", name, value, unit, target, unit)
		}
	}
	ask("cpu", o.HasCPU, o.CPU, p.CPUTarget, "%")
	ask("memory", o.HasMemory, o.Memory, p.MemoryTarget, "%")
	ask("requests", o.HasRPS, o.RPS, p.RPSTarget, "/s")
	since := o.Now.Sub(o.LastScaled)
	if want > o.Replicas {
		desired := min(want, p.MaxReplicas)
		if desired == o.Replicas {
			return Decision{ActionHold, o.Replicas, "at the maximum"}
		}
		if !o.LastScaled.IsZero() && since < time.Duration(p.ScaleUpCooldownSec)*time.Second {
			return Decision{ActionHold, o.Replicas, "scale-up cooldown"}
		}
		return Decision{ActionUp, desired, driver}
	}
	if missing {
		return Decision{ActionHold, o.Replicas, "a configured signal has no reading"}
	}
	if !asked {
		return Decision{ActionHold, o.Replicas, "no signal to act on"}
	}
	desired := max(want, p.MinReplicas)
	if desired >= o.Replicas {
		return Decision{ActionHold, o.Replicas, "within the targets"}
	}
	if !o.LastScaled.IsZero() && since < time.Duration(p.ScaleDownCooldownSec)*time.Second {
		return Decision{ActionHold, o.Replicas, "scale-down cooldown"}
	}
	return Decision{ActionDown, desired, "all signals below their targets"}
}
