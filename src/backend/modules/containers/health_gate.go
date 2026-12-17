// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// HealthGate makes a recreate wait for the replacement to prove itself before the old
// container is removed. A zero Timeout is no gate: the recreate behaves as Recreate does.
type HealthGate struct {
	// Timeout is how long the replacement has to report healthy, or to settle.
	Timeout time.Duration
	// Settle is how long a replacement without a healthcheck must stay running.
	Settle time.Duration
	// interval and callTimeout default to production values; tests shrink them.
	interval    time.Duration
	callTimeout time.Duration
	startMargin time.Duration
}

// HealthOutcome names how a health wait ended; the update runner records it as the cause.
type HealthOutcome string

// Health outcomes: the first two keep the replacement, the rest roll it back.
const (
	HealthHealthy    HealthOutcome = "healthy"
	HealthRunning    HealthOutcome = "running"
	HealthUnhealthy  HealthOutcome = "unhealthy"
	HealthExited     HealthOutcome = "exited"
	HealthRestarting HealthOutcome = "restarting"
	HealthTimeout    HealthOutcome = "timeout"
	// HealthCancelled is a wait whose caller went away; the old container is still restored.
	HealthCancelled HealthOutcome = "cancelled"
)

const (
	healthPollInterval = 2 * time.Second
	healthDetailLimit  = 300
	healthStartMargin  = 30 * time.Second
)

// HealthResult is the end of one health wait: the outcome and a sentence for the operator.
type HealthResult struct {
	Outcome HealthOutcome
	Detail  string
}

// Healthy reports whether the replacement may stay.
func (r HealthResult) Healthy() bool {
	return r.Outcome == HealthHealthy || r.Outcome == HealthRunning
}

// HealthGateError is a recreate the gate refused. RestoreErr is nil when the old container
// is back under its own name and state, which is what makes it a rollback and not a failure.
type HealthGateError struct {
	Result     HealthResult
	RestoreErr error
}

// Error says what the gate saw and whether the old container came back.
func (e *HealthGateError) Error() string {
	msg := fmt.Sprintf("the new container failed its health check (%s): %s", e.Result.Outcome, e.Result.Detail)
	if e.RestoreErr != nil {
		return msg + "; restoring the old container failed: " + e.RestoreErr.Error()
	}
	return msg + "; the old container was restored"
}

// Unwrap exposes a failed restore to errors.Is and errors.As.
func (e *HealthGateError) Unwrap() error { return e.RestoreErr }

// RolledBack reports whether the old container was restored.
func (e *HealthGateError) RolledBack() bool { return e.RestoreErr == nil }

// RecreateWithHealthGate is Recreate that keeps the old container, stopped and renamed, until
// the replacement passes gate, and restores it when the replacement does not.
func (s *Service) RecreateWithHealthGate(ctx context.Context, envID, id string, req RecreateRequest, gate HealthGate) (container.CreateResponse, error) {
	if gate.Timeout <= 0 {
		return s.recreate(ctx, envID, id, req, nil, nil)
	}
	return s.recreate(ctx, envID, id, req, nil, &gate)
}

func (g HealthGate) withDefaults() HealthGate {
	if g.interval <= 0 {
		g.interval = healthPollInterval
	}
	if g.callTimeout <= 0 {
		g.callTimeout = docker.CallTimeout
	}
	if g.startMargin <= 0 {
		g.startMargin = healthStartMargin
	}
	if g.Settle > g.Timeout {
		g.Settle = g.Timeout
	}
	return g
}

// startPeriod is the healthcheck start period the image declares; Docker reports a failing
// probe as "starting" until it ends, so a shorter wait would roll back a healthy start.
func startPeriod(info container.InspectResponse) time.Duration {
	if info.Config == nil || info.Config.Healthcheck == nil {
		return 0
	}
	return info.Config.Healthcheck.StartPeriod
}

// waitHealthy polls the replacement until judgeHealth decides, the wait runs out, or ctx is
// cancelled. Every inspect has its own deadline inside the wait's, so a wedged agent
// transport costs one call, not the whole wait.
func waitHealthy(ctx context.Context, cli *client.Client, id string, gate HealthGate) HealthResult {
	gate = gate.withDefaults()
	start := time.Now()
	wait := gate.Timeout
	extended := false
	lastSeen := "no answer from the Docker daemon"
	for {
		if ctx.Err() != nil {
			return cancelledResult(start, lastSeen)
		}
		remaining := time.Until(start.Add(wait))
		if remaining <= 0 {
			return HealthResult{Outcome: HealthTimeout, Detail: fmt.Sprintf("not healthy within %s; last seen: %s", wait, lastSeen)}
		}
		callCtx, callCancel := context.WithTimeout(ctx, min(gate.callTimeout, remaining))
		res, err := cli.ContainerInspect(callCtx, id, client.ContainerInspectOptions{})
		callCancel()
		if err == nil {
			if sp := startPeriod(res.Container); !extended && sp > wait {
				extended, wait = true, sp+gate.startMargin
				slog.Info("containers: health wait extended to the image's healthcheck start period",
					"container", id, "startPeriod", sp, "wait", wait)
			}
			if result, done := judgeHealth(res.Container, time.Since(start), gate); done {
				return result
			}
			lastSeen = describeState(res.Container)
		} else if ctx.Err() == nil {
			lastSeen = "inspect failed: " + err.Error()
		}
		timer := time.NewTimer(max(min(gate.interval, time.Until(start.Add(wait))), 0))
		select {
		case <-ctx.Done():
			timer.Stop()
			return cancelledResult(start, lastSeen)
		case <-timer.C:
		}
	}
}

func cancelledResult(start time.Time, lastSeen string) HealthResult {
	return HealthResult{Outcome: HealthCancelled, Detail: fmt.Sprintf("the wait was cancelled after %s; last seen: %s",
		time.Since(start).Round(time.Second), lastSeen)}
}

// judgeHealth decides on one inspect; done is false while the answer is still open.
func judgeHealth(info container.InspectResponse, elapsed time.Duration, gate HealthGate) (HealthResult, bool) {
	st := info.State
	if st == nil {
		return HealthResult{}, false
	}
	if st.Restarting || info.RestartCount > 0 {
		return HealthResult{Outcome: HealthRestarting, Detail: fmt.Sprintf("restarted %d time(s) after %s", info.RestartCount, elapsed.Round(time.Second))}, true
	}
	if !st.Running {
		return HealthResult{Outcome: HealthExited, Detail: fmt.Sprintf("exited with code %d after %s", st.ExitCode, elapsed.Round(time.Second))}, true
	}
	if st.Health != nil {
		switch st.Health.Status {
		case container.Healthy:
			return HealthResult{Outcome: HealthHealthy, Detail: "the healthcheck reports healthy"}, true
		case container.Unhealthy:
			return HealthResult{Outcome: HealthUnhealthy, Detail: "the healthcheck reports unhealthy: " + lastProbeOutput(st.Health)}, true
		}
		return HealthResult{}, false
	}
	if elapsed >= gate.Settle {
		return HealthResult{Outcome: HealthRunning, Detail: fmt.Sprintf("no healthcheck; still running after %s", gate.Settle)}, true
	}
	return HealthResult{}, false
}

func describeState(info container.InspectResponse) string {
	if info.State == nil {
		return "no state"
	}
	if info.State.Health != nil {
		return "health " + string(info.State.Health.Status)
	}
	return string(info.State.Status)
}

// lastProbeOutput is the newest healthcheck output, cut so a chatty probe cannot fill a row.
func lastProbeOutput(h *container.Health) string {
	for i := len(h.Log) - 1; i >= 0; i-- {
		if h.Log[i] == nil {
			continue
		}
		out := strings.TrimSpace(h.Log[i].Output)
		if len(out) > healthDetailLimit {
			out = out[:healthDetailLimit] + "..."
		}
		if out != "" {
			return out
		}
	}
	return "no probe output"
}
