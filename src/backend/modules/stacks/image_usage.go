// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// ErrStackTargetsSelf reports a stack that runs McHarbor itself; a build never
// redeploys it, because the redeploy would stop the process running the build.
var ErrStackTargetsSelf = errors.New("stacks: the stack runs McHarbor itself")

// ImageUser names a managed stack whose compose file references an image.
type ImageUser struct {
	EnvironmentID string
	Name          string
}

// maxComposeBytes bounds one compose file read while searching for an image.
const maxComposeBytes = 1 << 20

// imageLineRE finds `image:` values; the repository is matched on its own so a
// tag, a digest or a quote around it never hides the stack.
var imageLineRE = regexp.MustCompile(`(?m)^\s*(?:-\s*)?image:\s*["']?([^\s"'#]+)`)

// composeUsesRepository reports whether any `image:` line names repository,
// with or without a tag or digest. Variable-built names are not resolved.
func composeUsesRepository(compose, repository string) bool {
	repository = strings.ToLower(strings.TrimSpace(repository))
	if repository == "" {
		return false
	}
	for _, m := range imageLineRE.FindAllStringSubmatch(compose, -1) {
		ref := strings.ToLower(m[1])
		if i := strings.IndexByte(ref, '@'); i >= 0 {
			ref = ref[:i]
		}
		if i := strings.LastIndexByte(ref, ':'); i > strings.LastIndexByte(ref, '/') {
			ref = ref[:i]
		}
		if ref == repository {
			return true
		}
	}
	return false
}

// ManagedStacksUsingImage lists the managed Compose stacks whose compose file
// references repository, in every environment, so a build can offer them a
// redeploy.
func (s *Service) ManagedStacksUsingImage(ctx context.Context, repository string) ([]ImageUser, error) {
	all, err := s.listFromDB(ctx, "")
	if err != nil {
		return nil, err
	}
	var out []ImageUser
	for _, st := range all {
		if st.Orchestrator != "" && st.Orchestrator != OrchestratorCompose {
			continue
		}
		if st.EnvironmentID == nil || st.ProjectPath == "" || st.ComposeFile == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(st.ProjectPath, st.ComposeFile)) //nolint:gosec // the path is the managed stack's own project directory
		if err != nil || len(data) > maxComposeBytes {
			continue
		}
		if composeUsesRepository(string(data), repository) {
			out = append(out, ImageUser{EnvironmentID: *st.EnvironmentID, Name: st.Name})
		}
	}
	return out, nil
}

// RedeployForBuild pulls and recreates the managed stack name after a build
// pushed a new image. It refuses a stack that is not in envID, and one that
// runs McHarbor itself.
func (s *Service) RedeployForBuild(ctx context.Context, envID, name string) error {
	st, stackEnv, _, err := s.managedComposeContext(ctx, name)
	if err != nil {
		return err
	}
	if st == nil || stackEnv != envID {
		return fmt.Errorf("%w: %q", ErrStackNotFound, name)
	}
	if st.TargetsSelf {
		return ErrStackTargetsSelf
	}
	self, err := s.stackTargetsSelf(ctx, envID, st)
	if err != nil {
		return err
	}
	if self {
		return ErrStackTargetsSelf
	}
	res, err := s.UpdateManagedStack(withDeployAction(ctx, stacksc.ActionWebhookRedeploy), name)
	if err != nil {
		return err
	}
	if res == nil {
		return fmt.Errorf("%w: %q", ErrStackNotFound, name)
	}
	if res.HookRefusal != nil {
		return res.HookRefusal
	}
	if !res.Success {
		return errors.New(strings.TrimSpace(res.Error))
	}
	return nil
}
