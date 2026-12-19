// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/rs/xid"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// Sleep stops every container of a managed stack without removing it, so Wake brings the same
// containers back on the same networks. It is the scale-to-zero half of the stacks contract.
func (s *Service) Sleep(ctx context.Context, req stacksc.PowerRequest) error {
	return s.power(ctx, req, stacksc.ActionSleep, "stop", stacksc.SleptEvent)
}

// Wake starts the containers a Sleep stopped.
func (s *Service) Wake(ctx context.Context, req stacksc.PowerRequest) error {
	return s.power(ctx, req, stacksc.ActionWake, "start", stacksc.WokeEvent)
}

// Running counts the running containers of a managed stack in its own environment.
func (s *Service) Running(ctx context.Context, name string) (int, error) {
	st, err := s.byName(ctx, name)
	if err != nil {
		return 0, err
	}
	if st == nil {
		return 0, stacksc.ErrStackNotFound
	}
	containers, err := s.StackContainers(ctx, envOf(st), st.Name)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range containers {
		if c.State == "running" {
			n++
		}
	}
	return n, nil
}

// Ready reports whether a managed stack is up: something runs and no running container is still
// starting or failing its healthcheck.
func (s *Service) Ready(ctx context.Context, name string) (bool, error) {
	st, err := s.byName(ctx, name)
	if err != nil {
		return false, err
	}
	if st == nil {
		return false, stacksc.ErrStackNotFound
	}
	containers, err := s.StackContainers(ctx, envOf(st), st.Name)
	if err != nil {
		return false, err
	}
	return stackReady(containers), nil
}

// stackReady is Ready's rule over a container list. A container that exits after its work (an init job)
// does not hold the stack back; a running one with a healthcheck must report healthy. Older daemons
// leave Health out of the list, so the status text ("(health: starting)", "(unhealthy)") is read too.
func stackReady(containers []container.Summary) bool {
	running := 0
	for _, c := range containers {
		if c.State != container.StateRunning {
			continue
		}
		running++
		if c.Health != nil && (c.Health.Status == container.Starting || c.Health.Status == container.Unhealthy) {
			return false
		}
		if strings.Contains(c.Status, "(health: starting)") || strings.Contains(c.Status, "(unhealthy)") {
			return false
		}
	}
	return running > 0
}

func envOf(st *Stack) string {
	if st.EnvironmentID != nil {
		return *st.EnvironmentID
	}
	return ""
}

// power runs one compose verb over the whole stack under the deploy busy flag and records it on the
// history. The event goes out only after the flag is released, so a subscriber that scales the stack
// straight away (the autoscaler restoring its minimum after a wake) is not refused as busy.
func (s *Service) power(ctx context.Context, req stacksc.PowerRequest, action stacksc.DeployAction, verb string, ev *hooks.Event[stacksc.Power]) error {
	if req.StackName == "" {
		return stacksc.ErrStackNotFound
	}
	st, err := s.byName(ctx, req.StackName)
	if err != nil {
		return err
	}
	if st == nil {
		return stacksc.ErrStackNotFound
	}
	envID := envOf(st)
	if self, err := s.stackTargetsSelf(ctx, envID, st); err != nil {
		return fmt.Errorf("checking whether the stack runs McHarbor: %w", err)
	} else if self {
		return stacksc.ErrStackIsSelf
	}
	envVars, err := s.loadEnvVars(ctx, st.ID)
	if err != nil {
		return fmt.Errorf("reading the stack environment: %w", err)
	}
	if s.migrating(ctx, st.ID) || !s.hub.beginScale(st.ID) {
		return s.busyError(ctx, st.ID)
	}
	actor := req.Actor
	if actor == "" {
		_, actor = actorOf(ctx)
	}
	d := stacksc.Deploy{DeployID: xid.New().String(), StackID: st.ID, StackName: st.Name, EnvironmentID: envID, Action: action, Actor: actor}
	s.openDeploy(ctx, d, deployDeploying, "")
	store := context.WithoutCancel(ctx)
	if req.Reason != "" {
		s.setDeployDetail(store, d.DeployID, req.Reason)
	}
	res := s.runDockerCompose(ctx, []string{verb}, st.ProjectPath, envVars, envID)
	if res == nil || !res.Success {
		msg := "compose " + verb + " returned no result"
		if res != nil {
			msg = res.Error
		}
		s.setDeployStatus(store, d.DeployID, deployFailed, string(ErrStackDeployFailed), msg)
		s.hub.endScale(st.ID)
		slog.Warn("stacks: "+verb+" for scale-to-zero failed", "stack", st.Name, "error", msg)
		return fmt.Errorf("compose %s of stack %s: %s", verb, st.Name, msg)
	}
	s.setDeployStatus(store, d.DeployID, deploySucceeded, "", "")
	s.hub.endScale(st.ID)
	hooks.Publish(s.hub.Bus(), ev, stacksc.Power{StackID: st.ID, StackName: st.Name, EnvironmentID: envID, Actor: actor, Reason: req.Reason})
	return nil
}

var _ stacksc.Sleeper = (*Service)(nil)
