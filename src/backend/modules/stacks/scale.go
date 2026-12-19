// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/rs/xid"
	"gopkg.in/yaml.v3"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// composeScaleFile is the part of a compose file the scale check reads.
type composeScaleFile struct {
	Services map[string]composeScaleService `yaml:"services"`
}

type composeScaleService struct {
	ContainerName string      `yaml:"container_name"`
	NetworkMode   string      `yaml:"network_mode"`
	Ports         []yaml.Node `yaml:"ports"`
}

// scalableServices reads the services of a compose file and says, for each, whether it may run as
// replicas. container_name makes every replica claim one name, and a fixed host port (or host
// networking) makes every replica claim one port, so compose could start only the first.
func scalableServices(compose string) ([]stacksc.ScaleService, error) {
	var f composeScaleFile
	if err := yaml.Unmarshal([]byte(compose), &f); err != nil {
		return nil, fmt.Errorf("reading the compose file: %w", err)
	}
	names := make([]string, 0, len(f.Services))
	for name := range f.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]stacksc.ScaleService, 0, len(names))
	for _, name := range names {
		svc := f.Services[name]
		refusal := ""
		switch {
		case strings.TrimSpace(svc.ContainerName) != "":
			refusal = stacksc.RefusalContainerName
		case strings.EqualFold(strings.TrimSpace(svc.NetworkMode), "host") || hasFixedHostPort(svc.Ports):
			refusal = stacksc.RefusalFixedPorts
		}
		out = append(out, stacksc.ScaleService{Name: name, Refusal: refusal})
	}
	return out, nil
}

// hasFixedHostPort reports whether any port entry publishes one specific host port. A bare
// container port ("80") and a host range ("8000-8010:80") let the daemon pick per replica.
func hasFixedHostPort(ports []yaml.Node) bool {
	for i := range ports {
		n := &ports[i]
		switch n.Kind {
		case yaml.MappingNode:
			for j := 0; j+1 < len(n.Content); j += 2 {
				if n.Content[j].Value == "published" && isSinglePort(n.Content[j+1].Value) {
					return true
				}
			}
		case yaml.ScalarNode:
			if publishedOfShortPort(n.Value) != "" {
				return true
			}
		}
	}
	return false
}

// publishedOfShortPort returns the host port of a short-syntax entry (`[ip:]host:container[/proto]`)
// when it is one number, and "" when the entry names no host port or a range.
func publishedOfShortPort(entry string) string {
	entry = strings.TrimSpace(entry)
	if i := strings.IndexByte(entry, '/'); i >= 0 {
		entry = entry[:i]
	}
	parts := strings.Split(entry, ":")
	if len(parts) < 2 {
		return ""
	}
	host := parts[len(parts)-2]
	if isSinglePort(host) {
		return host
	}
	return ""
}

func isSinglePort(s string) bool {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return err == nil && n > 0
}

// scaleComposeOf reads the compose file of a managed stack.
func (s *Service) scaleComposeOf(st *Stack) (string, error) {
	raw, err := os.ReadFile(filepath.Join(st.ProjectPath, st.ComposeFile))
	if err != nil {
		return "", fmt.Errorf("reading the compose file of stack %q: %w", st.Name, err)
	}
	return string(raw), nil
}

// Describe returns the managed stack called name with its services and which may be scaled, or nil
// when McHarbor does not manage a stack of that name.
func (s *Service) Describe(ctx context.Context, name string) (*stacksc.StackInfo, error) {
	st, err := s.byName(ctx, name)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, nil
	}
	compose, err := s.scaleComposeOf(st)
	if err != nil {
		return nil, err
	}
	svcs, err := scalableServices(compose)
	if err != nil {
		return nil, err
	}
	env := ""
	if st.EnvironmentID != nil {
		env = *st.EnvironmentID
	}
	// The stack that runs McHarbor cannot be scaled: every service is refused, so a policy for it is
	// turned down at save and the loop never retries a scale that Scale would refuse.
	if self, err := s.stackTargetsSelf(ctx, env, st); err != nil {
		slog.Warn("stacks: checking whether a stack runs McHarbor failed", "stack", st.Name, "error", err)
	} else if self {
		for i := range svcs {
			svcs[i].Refusal = stacksc.RefusalSelf
		}
	}
	return &stacksc.StackInfo{ID: st.ID, Name: st.Name, EnvironmentID: env, Services: svcs}, nil
}

// Scale changes how many containers one service of a managed stack runs. It is not a deploy: the
// compose file is untouched, so no before or after hook runs and the loop guards do not count it.
// The change is written to the stack's history and published as stacks.scaled once compose confirms it.
func (s *Service) Scale(ctx context.Context, req stacksc.ScaleRequest) error {
	if req.StackName == "" || req.Service == "" || req.Replicas < 0 || req.Replicas > stacksc.MaxScaleReplicas {
		return stacksc.ErrScaleInvalid
	}
	st, err := s.byName(ctx, req.StackName)
	if err != nil {
		return err
	}
	if st == nil {
		return stacksc.ErrStackNotFound
	}
	compose, err := s.scaleComposeOf(st)
	if err != nil {
		return err
	}
	svcs, err := scalableServices(compose)
	if err != nil {
		return err
	}
	found := false
	for _, sv := range svcs {
		if sv.Name != req.Service {
			continue
		}
		found = true
		if sv.Refusal != "" {
			return &stacksc.NotScalableError{Service: req.Service, Reason: sv.Refusal}
		}
	}
	if !found {
		return stacksc.ErrStackNotFound
	}
	envID := ""
	if st.EnvironmentID != nil {
		envID = *st.EnvironmentID
	}
	if self, err := s.stackTargetsSelf(ctx, envID, st); err != nil {
		return fmt.Errorf("checking whether the stack runs McHarbor: %w", err)
	} else if self {
		return &stacksc.NotScalableError{Service: req.Service, Reason: stacksc.RefusalSelf}
	}
	envVars, err := s.loadEnvVars(ctx, st.ID)
	if err != nil {
		return fmt.Errorf("reading the stack environment: %w", err)
	}
	// Same busy flag as a deploy: skipped while one runs or waits on its hook, and a deploy is
	// refused while this runs.
	if s.migrating(ctx, st.ID) || !s.hub.beginScale(st.ID) {
		return s.busyError(ctx, st.ID)
	}
	defer s.hub.endScale(st.ID)

	from := s.runningReplicas(ctx, envID, st.Name, req.Service)
	actor := req.Actor
	if actor == "" {
		_, actor = actorOf(ctx)
	}
	d := stacksc.Deploy{DeployID: xid.New().String(), StackID: st.ID, StackName: st.Name, EnvironmentID: envID,
		Action: stacksc.ActionScale, Actor: actor, ComposeHash: composeHashOf([]byte(compose))}
	note := fmt.Sprintf("%s %d -> %d", req.Service, from, req.Replicas)
	if req.Reason != "" {
		note += ": " + req.Reason
	}
	s.openDeploy(ctx, d, deployDeploying, "")
	store := context.WithoutCancel(ctx)
	s.setDeployDetail(store, d.DeployID, note)

	args := []string{"up", "-d", "--no-deps", "--no-recreate", "--scale", req.Service + "=" + strconv.Itoa(req.Replicas), req.Service}
	res := s.runDockerCompose(ctx, args, st.ProjectPath, envVars, envID)
	if res == nil || !res.Success {
		msg := "the scale returned no result"
		if res != nil {
			msg = res.Error
		}
		s.setDeployStatus(store, d.DeployID, deployFailed, string(ErrStackDeployFailed), msg)
		return fmt.Errorf("scaling %s of stack %s: %s", req.Service, st.Name, msg)
	}
	s.setDeployStatus(store, d.DeployID, deploySucceeded, "", "")
	hooks.Publish(s.hub.Bus(), stacksc.ScaledEvent, stacksc.Scaled{StackID: st.ID, StackName: st.Name, EnvironmentID: envID,
		Service: req.Service, From: from, To: req.Replicas, Actor: actor, Reason: req.Reason})
	return nil
}

// runningReplicas counts the running containers of one service, or 0 when the daemon cannot be read:
// the count only labels the history entry, compose decides what runs.
func (s *Service) runningReplicas(ctx context.Context, envID, stack, service string) int {
	if s.dockerPool == nil {
		return 0
	}
	containers, err := s.StackContainers(ctx, envID, stack)
	if err != nil {
		slog.Debug("stacks: counting replicas failed", "stack", stack, "service", service, "error", err)
		return 0
	}
	n := 0
	for _, c := range containers {
		if c.Labels["com.docker.compose.service"] == service && c.State == "running" {
			n++
		}
	}
	return n
}

// setDeployDetail stores the note a history row shows beside its action.
func (s *Service) setDeployDetail(ctx context.Context, id, detail string) {
	if len(detail) > maxDetail {
		detail = detail[:maxDetail]
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE stack_deploys SET detail = ? WHERE id = ?`, detail, id); err != nil {
		slog.Error("stacks: recording the scale note failed", "deploy", id, "error", err)
	}
}

var _ stacksc.Scaler = (*Service)(nil)
