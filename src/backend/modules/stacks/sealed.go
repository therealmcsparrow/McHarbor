// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"

	"github.com/moby/moby/client"
	"gopkg.in/yaml.v3"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// sealedPort holds the sealed-secrets contract the module was mounted with; nil means plain storage.
// It is package-level because several Services are built outside the module (the composition root's
// adapters) and every one of them must deploy to the same storage.
var sealedPort atomic.Pointer[sealedsecrets.Port]

// setSealedSecrets records the sealed-secrets port; nil clears it.
func setSealedSecrets(p sealedsecrets.Port) {
	if p == nil {
		sealedPort.Store(nil)
		return
	}
	sealedPort.Store(&p)
}

// sealedAtRest returns where an environment's sealed volumes live; plain without the secrets module.
func sealedAtRest(ctx context.Context, envID string) (docker.AtRest, error) {
	p := sealedPort.Load()
	if p == nil {
		return docker.AtRest{Mode: docker.AtRestPlain}, nil
	}
	at, err := (*p).AtRest(ctx, envID)
	if err != nil {
		return docker.AtRest{}, fmt.Errorf("reading sealed storage of environment %s: %w", envID, err)
	}
	return docker.AtRest{Mode: at.Mode, Root: at.Root}, nil
}

// sealedCandidates lists the volume names a compose file's top-level volumes can resolve to: the
// declared name, the external name, and the project-prefixed default compose derives.
func sealedCandidates(raw []byte, project string) []string {
	var doc struct {
		Volumes map[string]any `yaml:"volumes"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	var names []string
	add := func(n string) {
		if n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	for key, def := range doc.Volumes {
		add(key)
		add(project + "_" + key)
		spec, ok := def.(map[string]any)
		if !ok {
			continue
		}
		if n, ok := spec["name"].(string); ok {
			add(n)
		}
		if ext, ok := spec["external"].(map[string]any); ok {
			if n, ok := ext["name"].(string); ok {
				add(n)
			}
		}
	}
	slices.Sort(names)
	return names
}

// checkSealedVolumes refuses a deploy that mounts a sealed volume another owner holds. The owner is
// the stack's id, so a recreated stack of the same name cannot claim its predecessor's volume.
func (s *Service) checkSealedVolumes(ctx context.Context, projectPath, envID string) error {
	raw, err := os.ReadFile(filepath.Join(projectPath, "docker-compose.yml"))
	if err != nil {
		// No compose file to read: compose itself reports that, there is nothing to check here.
		return nil //nolint:nilerr // a missing file is compose's error to report
	}
	stackName := filepath.Base(projectPath)
	names := sealedCandidates(raw, stackName)
	if len(names) == 0 {
		return nil
	}
	owner := stackName
	if st, err := s.ByName(ctx, stackName); err != nil {
		return fmt.Errorf("looking up stack %s: %w", stackName, err)
	} else if st != nil {
		owner = st.ID
	}
	cli, err := s.dockerPool.GetContext(ctx, envID)
	if err != nil {
		return fmt.Errorf("getting docker client to check sealed volumes: %w", err)
	}
	if err := docker.CheckSealedMounts(ctx, cli, owner, names); err != nil {
		slog.Warn("stacks: refusing a deploy that mounts a sealed volume", "stack", stackName, "env", envID, "error", err)
		return err
	}
	return nil
}

// refusesSealedRecreate reports whether a compose verb (re)creates containers, the only ones the
// sealed-volume check gates: a stop, start or down of a stack must keep working.
func refusesSealedRecreate(args []string) bool {
	return len(args) > 0 && (args[0] == "up" || args[0] == "create")
}

// clearRematerialiseMark drops volume's "redeploy needed" mark once a deploy has rewritten it under
// the environment's current storage; a failure is logged, because the mark only drives a notice.
func clearRematerialiseMark(ctx context.Context, envID, volume string) {
	p := sealedPort.Load()
	if p == nil {
		return
	}
	if err := (*p).ClearRematerialise(ctx, envID, volume); err != nil {
		slog.Warn("clearing the sealed rematerialise mark failed", "env", envID, "volume", volume, "error", err)
	}
}

// withClearHelperImage gives a TPM at-rest the pinned helper image its clear step runs: that step
// needs a shell, which the stack's own image may lack (distroless). When the helper image cannot be
// had, the clear runs on the stack's image as before, and refuses the deploy if that has no shell.
func withClearHelperImage(ctx context.Context, cli *client.Client, at docker.AtRest) docker.AtRest {
	if at.Mode != docker.AtRestTPM {
		return at
	}
	img, err := helperctr.Resolve(ctx, cli)
	if err != nil {
		slog.Warn("sealed storage: helper image unavailable, clearing with the stack's own image", "error", err)
		return at
	}
	at.HelperImage = img
	return at
}

// sealedDeleteImage resolves, only when RemoveSecretVolume asks, the pinned helper image that deletes a
// TPM secret volume's files once the volume is gone; "" (logged) leaves them, and RemoveSecretVolume reports that.
func sealedDeleteImage(cli *client.Client) func(context.Context) string {
	return func(ctx context.Context) string {
		img, err := helperctr.Resolve(ctx, cli)
		if err != nil {
			slog.Warn("sealed storage: helper image unavailable for deleting secret files", "error", err)
			return ""
		}
		return img
	}
}
