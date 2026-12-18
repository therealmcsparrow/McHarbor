// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"errors"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// DecisionPausedAsleep is the note a policy carries while scale-to-zero has its stack asleep: there
// is nothing to measure, and the loop holds until the stack wakes.
const DecisionPausedAsleep = "paused_asleep"

// wokeRetries bounds how often restoring the minimum after a wake waits out a busy stack.
const wokeRetries = 30

// wokeRetry is the wait between those tries; a test shortens it.
var wokeRetry = time.Second

// OnSlept pauses every enabled policy of a stack scale-to-zero just stopped.
func (e *Engine) OnSlept(ctx context.Context, p stacksc.Power) {
	recs, err := e.st.forStack(ctx, p.StackName)
	if err != nil {
		e.log.Warn("autoscaler: reading the policies of a sleeping stack failed", "stack", p.StackName, "error", err)
		return
	}
	for _, rec := range recs {
		if !rec.Enabled {
			continue
		}
		e.Forget(rec.StackName, rec.Service)
		e.note(ctx, rec, DecisionPausedAsleep)
	}
}

// OnWoke puts every enabled service of a woken stack back at its minimum. The wake starts the replicas
// that were running when the stack went to sleep, which describes the load of an hour ago, not of the
// first request; from the minimum the loop scales up again as the load asks.
func (e *Engine) OnWoke(ctx context.Context, p stacksc.Power) {
	recs, err := e.st.forStack(ctx, p.StackName)
	if err != nil {
		e.log.Warn("autoscaler: reading the policies of a woken stack failed", "stack", p.StackName, "error", err)
		return
	}
	for _, rec := range recs {
		if !rec.Enabled {
			continue
		}
		e.Forget(rec.StackName, rec.Service)
		err := e.restoreMinimum(ctx, rec)
		switch {
		case err == nil:
			e.note(ctx, rec, "woke: back to the minimum")
		case errors.Is(err, stacksc.ErrScaleBusy):
			e.note(ctx, rec, "deploy_in_progress")
		default:
			e.log.Error("autoscaler: restoring the minimum after a wake failed", "stack", rec.StackName, "service", rec.Service, "error", err)
			e.note(ctx, rec, "scale_failed")
		}
	}
}

func (e *Engine) restoreMinimum(ctx context.Context, rec Record) error {
	var err error
	for i := 0; i < wokeRetries; i++ {
		err = e.scaler.Scale(ctx, stacksc.ScaleRequest{StackName: rec.StackName, Service: rec.Service, Replicas: rec.MinReplicas,
			Actor: actor, Reason: "woken from sleep: back to the minimum"})
		if !errors.Is(err, stacksc.ErrScaleBusy) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wokeRetry):
		}
	}
	return err
}
