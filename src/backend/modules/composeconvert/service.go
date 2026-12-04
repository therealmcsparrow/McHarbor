// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package composeconvert converts running containers into a managed Compose stack.
package composeconvert

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/composegen"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/envredact"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Service generates and adopts Compose projects.
type Service struct {
	engine Engine
	stacks StackDeployer
	pinned []string
}

// NewService builds a Service; pinned are the root-of-trust values envredact must always withhold.
func NewService(engine Engine, stacks StackDeployer, pinned []string) *Service {
	return &Service{engine: engine, stacks: stacks, pinned: pinned}
}

type fetched struct {
	inputs []composegen.Input
	names  []string
	ids    []string
}

func (s *Service) fetch(ctx context.Context, envID string, ids []string) (*fetched, error) {
	ids = dedupe(ids)
	if len(ids) == 0 {
		return nil, ErrNoContainers
	}
	if len(ids) > MaxContainers {
		return nil, ErrTooMany
	}
	out := &fetched{}
	for _, id := range ids {
		info, err := s.engine.Inspect(ctx, envID, id)
		if err != nil {
			return nil, err
		}
		if coredocker.IsMcHarborInstance(info) {
			return nil, ErrSelf
		}
		in := composegen.Input{Inspect: info}
		if info.Config != nil {
			in.Image = s.engine.ImageDefaults(ctx, envID, info.Config.Image)
		}
		out.inputs = append(out.inputs, in)
		out.names = append(out.names, strings.TrimPrefix(info.Name, "/"))
		out.ids = append(out.ids, info.ID)
	}
	return out, nil
}

func (s *Service) generate(f *fetched) (*composegen.Result, error) {
	policy := envredact.Policy{Pinned: s.pinned}
	return composegen.Generate(f.inputs, composegen.Options{
		WithholdEnv:     policy.Withhold,
		SecretMountPath: secrets.SecretMountPath,
	})
}

// Preview generates the project for ids without changing anything. Variable values are masked,
// so the response is as safe to show as a redacted inspect.
func (s *Service) Preview(ctx context.Context, envID string, ids []string) (*Preview, error) {
	f, err := s.fetch(ctx, envID, ids)
	if err != nil {
		return nil, err
	}
	res, err := s.generate(f)
	if err != nil {
		return nil, err
	}
	masked := make(map[string]string, len(res.Variables))
	for k := range res.Variables {
		masked[k] = envredact.Marker
	}
	return &Preview{Result: *res, MaskedVariables: masked}, nil
}

// Adopt creates the stack and, unless req.DryRun, moves the containers under it. Each original is
// renamed and stopped rather than deleted until the stack is up, so a failed start puts every
// container back; volumes are never removed.
func (s *Service) Adopt(ctx context.Context, envID string, req AdoptRequest) (*AdoptResult, error) {
	f, err := s.fetch(ctx, envID, req.ContainerIDs)
	if err != nil {
		return nil, err
	}
	for _, in := range f.inputs {
		if in.Inspect.Config != nil && in.Inspect.Config.Labels["com.docker.compose.project"] != "" {
			return nil, ErrInProject
		}
	}
	res, err := s.generate(f)
	if err != nil {
		return nil, err
	}
	if err := s.stacks.Create(ctx, StackCreate{
		Name: req.StackName, Compose: res.YAML, EnvVars: res.Variables, EnvironmentID: envID, SecretFileMode: res.SecretFileMode,
	}); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAdopt, err)
	}
	out := &AdoptResult{StackName: req.StackName, DryRun: req.DryRun, Services: res.Services, Notes: res.Notes, Leftovers: []string{}}
	if req.DryRun {
		return out, nil
	}
	return out, s.recreate(ctx, envID, req.StackName, f, out)
}

type parked struct {
	id, name, tmp string
	running       bool
}

func (s *Service) recreate(ctx context.Context, envID, stack string, f *fetched, out *AdoptResult) error {
	var done []parked
	rollback := func() {
		if err := s.stacks.Discard(ctx, stack); err != nil {
			slog.Error("composeconvert: discarding the stack failed", "env", envID, "stack", stack, "error", err)
		}
		for i := len(done) - 1; i >= 0; i-- {
			p := done[i]
			if err := s.engine.Rename(ctx, envID, p.id, p.name); err != nil {
				slog.Error("composeconvert: restoring a container name failed", "env", envID, "container", p.name, "error", err)
				continue
			}
			if p.running {
				if err := s.engine.Start(ctx, envID, p.id); err != nil {
					slog.Error("composeconvert: restarting a container failed", "env", envID, "container", p.name, "error", err)
				}
			}
		}
	}
	for i, in := range f.inputs {
		p := parked{id: f.ids[i], name: f.names[i], running: in.Inspect.State != nil && in.Inspect.State.Running}
		p.tmp = fmt.Sprintf("%s-precompose-%s", p.name, shortID(p.id))
		if err := s.engine.Rename(ctx, envID, p.id, p.tmp); err != nil {
			rollback()
			return fmt.Errorf("%w: %w", ErrRecreate, err)
		}
		done = append(done, p)
		if p.running {
			if err := s.engine.Stop(ctx, envID, p.id); err != nil {
				rollback()
				return fmt.Errorf("%w: %w", ErrRecreate, err)
			}
		}
	}
	if err := s.stacks.Up(ctx, stack); err != nil {
		rollback()
		return fmt.Errorf("%w: %w", ErrRecreate, err)
	}
	for _, p := range done {
		if err := s.engine.Remove(ctx, envID, p.id); err != nil {
			slog.Warn("composeconvert: removing a replaced container failed", "env", envID, "container", p.tmp, "error", err)
			out.Leftovers = append(out.Leftovers, p.tmp)
		}
	}
	sort.Strings(out.Leftovers)
	return nil
}

func shortID(id string) string {
	if len(id) > 6 {
		return id[:6]
	}
	return id
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
