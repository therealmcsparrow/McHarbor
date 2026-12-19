// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/container"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// SecretRefUnlinkedError refuses a recreate whose environment would resolve a `${secret:...}`
// that McHarbor never linked for this container. Variable names the environment variable.
type SecretRefUnlinkedError struct {
	Variable string
}

func (e *SecretRefUnlinkedError) Error() string {
	return fmt.Sprintf("containers: the variable %s carries a vault reference McHarbor never linked for this container", e.Variable)
}

// permSecretsUse is the key the secrets module registers; this module may not import it.
const permSecretsUse rbac.Permission = "secrets.use"

// secretLinkReader is the part of the vault the link check reads; *secrets.Service satisfies it.
type secretLinkReader interface {
	LinkedNames(ctx context.Context, resourceType string, resourceIDs ...string) (map[string][]string, error)
	VisibleSecret(ctx context.Context, name, envID, stackName string) (*secrets.Secret, error)
}

// SetSecretUsePermission wires the secrets.use check a reference newly typed into a recreate
// needs. Unwired, such a reference is refused.
func (s *Service) SetSecretUsePermission(check func(ctx context.Context, userID, envID string) (bool, error)) {
	s.canUseSecret = check
}

// checkSecretLinks decides which references in env a recreate may resolve. One McHarbor recorded
// resolving for this container (by name or id, per variable) resolves. One the caller typed into
// this request, different from what the container runs and from its refs label, is a new link and
// needs secrets.use. Anything else is refused: a literal in the runtime environment, a label any
// Docker client could have written, or a reference from a repository.
func (s *Service) checkSecretLinks(ctx context.Context, envID string, info container.InspectResponse, requested, env []string) error {
	if s.resolver == nil {
		return nil
	}
	var runtime []string
	var labels map[string]string
	if info.Config != nil {
		runtime, labels = info.Config.Env, info.Config.Labels
	}
	runtimeVals, requestedVals := envValues(runtime), envValues(requested)
	labelRefs := decodeSecretRefs(labels[secretRefsLabel])
	var linked map[string][]string
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		refs, err := vaultRefs(key, secrets.ReferencesIn(value))
		if err != nil {
			return err
		}
		if len(refs) == 0 {
			continue
		}
		reader, ok := s.resolver.(secretLinkReader)
		if !ok {
			return &SecretRefUnlinkedError{Variable: key}
		}
		if linked == nil {
			l, err := reader.LinkedNames(ctx, "container", strings.TrimPrefix(info.Name, "/"), info.ID)
			if err != nil {
				return err
			}
			linked = l
		}
		unlinked := slices.DeleteFunc(slices.Clone(refs), func(ref string) bool { return slices.Contains(linked[key], ref) })
		if len(unlinked) == 0 {
			continue
		}
		// A variable with recorded rows takes only those names, unless the caller is typing a new
		// value; a variable with none (an older container) recovers through secrets.use, and the
		// resolve that follows records it.
		typed, given := requestedVals[key]
		typedNew := given && typed == value && typed != runtimeVals[key] && typed != labelRefs[key]
		if len(linked[key]) > 0 && !typedNew {
			return &SecretRefUnlinkedError{Variable: key}
		}
		if err := s.requireSecretUse(ctx, reader, envID, key, unlinked); err != nil {
			return err
		}
	}
	return nil
}

// checkCreateSecrets refuses a new container whose environment references a secret the caller may
// not use: a create makes a link, so it takes secrets.use where each secret lives. The resolve that
// follows records the links a later recreate relies on.
func (s *Service) checkCreateSecrets(ctx context.Context, envID string, env []string) error {
	if s.resolver == nil {
		return nil
	}
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		refs, err := vaultRefs(key, secrets.ReferencesIn(value))
		if err != nil {
			return err
		}
		if len(refs) == 0 {
			continue
		}
		reader, ok := s.resolver.(secretLinkReader)
		if !ok {
			return &SecretRefUnlinkedError{Variable: key}
		}
		if err := s.requireSecretUse(ctx, reader, envID, key, refs); err != nil {
			return err
		}
	}
	return nil
}

// requireSecretUse refuses key unless a signed-in caller holds secrets.use on each name where the
// secret it resolves to lives.
func (s *Service) requireSecretUse(ctx context.Context, reader secretLinkReader, envID, key string, names []string) error {
	user := auth.UserFromContext(ctx)
	if user == nil || s.canUseSecret == nil {
		return &SecretRefUnlinkedError{Variable: key}
	}
	for _, name := range names {
		if secrets.ValidateName(name) != nil {
			return &SecretRefUnlinkedError{Variable: key}
		}
		sec, err := reader.VisibleSecret(ctx, name, envID, "")
		if err != nil {
			return err
		}
		if sec == nil || sec.System {
			return &SecretRefUnlinkedError{Variable: key}
		}
		scope := ""
		if sec.EnvironmentID != nil {
			scope = *sec.EnvironmentID
		}
		ok, err := s.canUseSecret(ctx, user.ID, scope)
		if err != nil {
			return fmt.Errorf("containers: checking secrets.use on %s: %w", name, err)
		}
		if !ok {
			return &SecretRefUnlinkedError{Variable: key}
		}
	}
	return nil
}

// vaultRefs keeps the vault names in refs, which the link rules govern. An `ext://` reference is
// left to its source's own approval, which prepareSecrets asks for under the container's Docker id
// (or a create's one-off id): saving it needs secrets.use on that source, and an unattended
// recreate resolves only one approved for this very container. A malformed one is refused here.
func vaultRefs(key string, refs []string) ([]string, error) {
	out := refs[:0:0]
	for _, ref := range refs {
		switch {
		case secrets.ExternalReference(ref):
			continue
		case strings.HasPrefix(ref, "ext://"):
			return nil, &SecretRefUnlinkedError{Variable: key}
		}
		out = append(out, ref)
	}
	return out, nil
}

// envValues maps a `KEY=value` slice; the first occurrence of a key wins, as in Docker.
func envValues(env []string) map[string]string {
	out := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if _, seen := out[key]; !seen {
			out[key] = value
		}
	}
	return out
}
