// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"path"
	"strings"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// NodeStackDeploy is the trigger that fires when a stack deploy starts, succeeds or fails.
const NodeStackDeploy = "stack-deploy-trigger"

// Stack deploy phases a stack-deploy-trigger node can be set to.
const (
	PhaseStarted  = "started"
	PhaseDeployed = "deployed"
	PhaseFailed   = "failed"
)

// StackDeployMatches reports whether a stack-deploy-trigger node's config accepts a deploy event:
// an empty phase accepts every phase, and an empty stack or environment filter accepts any. The
// stack filter is a path.Match pattern, so "web-*" covers a family of stacks.
func StackDeployMatches(cfg map[string]interface{}, phase, stackName, environmentID string) bool {
	if want, _ := cfg["phase"].(string); want != "" && want != phase {
		return false
	}
	if want, _ := cfg["environment"].(string); want != "" && want != environmentID {
		return false
	}
	want, _ := cfg["stack"].(string)
	want = strings.TrimSpace(want)
	if want == "" {
		return true
	}
	ok, err := path.Match(want, stackName)
	return err == nil && ok
}

// StackDeployPayload is the trigger message payload of one deploy event, which is also what a
// stack's before-deploy hook receives.
func StackDeployPayload(phase string, d stacksc.Deploy) map[string]any {
	return d.Payload(phase)
}

// SubscribeStackDeploy fires the stack-deploy-trigger nodes on the three stack deploy events, for
// the workflows whose trigger accepts the event's phase, stack and environment.
func SubscribeStackDeploy(bus *hooks.Bus, ts *TriggerService, logger *slog.Logger) error {
	subscribe := func(ev *hooks.Event[stacksc.Deploy], phase string) error {
		_, err := hooks.Subscribe(bus, ev, func(ctx context.Context, d stacksc.Deploy) {
			payload := StackDeployPayload(phase, d)
			// The run this starts is marked, so a deploy it makes is counted against the loop cap.
			ctx = stacksc.WithAutomated(ctx, stacksc.OriginEvent)
			// The run this starts is marked, so a deploy it makes is counted against the loop cap.
			if _, err := ts.FirePluginTrigger(ctx, NodeStackDeploy, maps.Clone(payload), func(b PluginTriggerBinding) bool {
				return StackDeployMatches(b.Config, phase, d.StackName, d.EnvironmentID)
			}); err != nil {
				logger.Error("stacks: firing the deploy trigger failed", "error", err, "phase", phase, "stack", d.StackName)
			}
		})
		if err != nil {
			return fmt.Errorf("subscribing to %s: %w", ev.Name(), err)
		}
		return nil
	}
	for _, s := range []struct {
		ev    *hooks.Event[stacksc.Deploy]
		phase string
	}{
		{stacksc.DeployStartedEvent, PhaseStarted},
		{stacksc.DeployedEvent, PhaseDeployed},
		{stacksc.DeployFailedEvent, PhaseFailed},
	} {
		if err := subscribe(s.ev, s.phase); err != nil {
			return err
		}
	}
	return nil
}
