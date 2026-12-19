// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// maxAllowedSecrets bounds one stack's allow-list.
const maxAllowedSecrets = 100

// permSecretsUse is the key the secrets module registers; this module may not import it.
const permSecretsUse rbac.Permission = "secrets.use"

// ErrAllowedSecretsInvalid refuses a list longer than maxAllowedSecrets or holding a name the
// vault could never store.
var ErrAllowedSecretsInvalid = errors.New("gitops: the allowed vault secrets are not valid")

// SecretNotAllowedError refuses a deploy from a repository whose compose or env file references
// a vault secret the stack's Git source does not list. Nothing is saved or deployed.
type SecretNotAllowedError struct {
	Stack  string
	Secret string
}

func (e *SecretNotAllowedError) Error() string {
	return fmt.Sprintf("gitops: stack %s references the vault secret %s, which its Git source does not allow", e.Stack, e.Secret)
}

// message is what a promotion or push result records: the code in brackets, then the sentence.
func (e *SecretNotAllowedError) message(ctx context.Context) string {
	return fmt.Sprintf("deploying stack %s was refused [%s]: %s", e.Stack, ErrGitopsSecretNotAllowed,
		i18n.Tf(i18n.FromContext(ctx), ErrGitopsSecretNotAllowed, e.Stack, e.Secret))
}

// ComposeTooManyDocumentsError refuses a deploy whose Compose file holds more YAML documents than
// the check reads; a reference past the limit would otherwise go unseen.
type ComposeTooManyDocumentsError struct {
	Stack string
}

func (e *ComposeTooManyDocumentsError) Error() string {
	return fmt.Sprintf("gitops: the compose file of stack %s has more than %d YAML documents", e.Stack, maxComposeDocuments)
}

func (e *ComposeTooManyDocumentsError) message(ctx context.Context) string {
	return fmt.Sprintf("deploying stack %s was refused [%s]: %s", e.Stack, ErrGitopsComposeTooManyDocuments,
		i18n.Tf(i18n.FromContext(ctx), ErrGitopsComposeTooManyDocuments, e.Stack, maxComposeDocuments))
}

// deployRefusal is a repository deploy refused before anything was saved; message is what the
// push or promotion result records.
type deployRefusal interface {
	error
	message(ctx context.Context) string
}

// AllowedSecretDeniedError names the secret the caller may not allow: it does not exist at the
// stack's scope, is host-managed, or the caller lacks secrets.use where it lives.
type AllowedSecretDeniedError struct {
	Secret string
}

func (e *AllowedSecretDeniedError) Error() string {
	return "gitops: the vault secret " + e.Secret + " cannot be allowed by this caller"
}

// AllowedSecretsInput is the body of PUT /gitops/stacks/{name}/allowed-secrets: the whole list.
type AllowedSecretsInput struct {
	Secrets []string `json:"secrets"`
}

// refuseUnlistedSecrets returns a *SecretNotAllowedError for the first reference that the
// repository's Compose file or env variables make and allowed does not list, or a
// *ComposeTooManyDocumentsError for a Compose file too long to check. An env value equal to what
// the stack already stores is skipped: it is the operator's own link written back to Git.
func refuseUnlistedSecrets(stack string, allowed []string, compose string, env, stored map[string]string) error {
	refs, err := composeReferences(compose)
	if errors.Is(err, errComposeTooManyDocuments) {
		return &ComposeTooManyDocumentsError{Stack: stack}
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := env[k]
		if prev, ok := stored[k]; ok && prev == v {
			continue
		}
		refs = append(refs, secrets.ReferencesIn(v)...)
		refs = append(refs, secrets.ReferencesIn(interpolate(v))...)
	}
	for _, ref := range refs {
		if !slices.Contains(allowed, ref) {
			return &SecretNotAllowedError{Stack: stack, Secret: ref}
		}
	}
	return nil
}

// allowedSecretsOf reads the allow-list of the stack called name in envID, by that stack's id. A
// stack that does not exist there yet, or has no Git source, has an empty list, so a repository
// deploy into it may reference nothing.
func (s *Service) allowedSecretsOf(ctx context.Context, name, envID string) ([]string, error) {
	var stackID string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM stacks WHERE name = ? AND COALESCE(environment_id, '') = ? LIMIT 1`, name, envID).Scan(&stackID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gitops: reading the stack %s: %w", name, err)
	}
	var raw string
	err = s.db.QueryRowContext(ctx,
		`SELECT allowed_secrets FROM gitops_stack_sources WHERE stack_id = ? LIMIT 1`, stackID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gitops: reading the allowed vault secrets of stack %s: %w", name, err)
	}
	return decodeStringList(raw), nil
}

// cleanAllowedSecrets trims, de-duplicates and sorts names, refusing one the vault could not hold.
func cleanAllowedSecrets(names []string) ([]string, error) {
	out := make([]string, 0, len(names))
	for _, n := range names {
		n = strings.TrimSpace(n)
		if !secrets.ListableName(n) {
			return nil, fmt.Errorf("%w: %q", ErrAllowedSecretsInvalid, n)
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	if len(out) > maxAllowedSecrets {
		return nil, ErrAllowedSecretsInvalid
	}
	sort.Strings(out)
	return out, nil
}

// SetAllowedSecrets replaces the allow-list of the stack called name. Each name not already on
// the list must resolve, for this stack, to a user secret the caller holds secrets.use on at that
// secret's scope; removing a name grants nothing and needs no key. The caller checks stacks.manage.
//
// An `ext://` name is listed by approving it for the stack and unlisted by revoking that approval.
// The approvals live with the secrets module, so the change is made all-or-nothing by undoing:
// if any approval is refused or the list cannot be saved, every approval this call added is
// revoked again (one that existed before is left alone). A revocation for a removed name is not
// undone if the save then fails; that fails closed, the name merely stops resolving.
func (s *Service) SetAllowedSecrets(ctx context.Context, name, userID string, names []string) (*StackSource, []string, []string, error) {
	clean, err := cleanAllowedSecrets(names)
	if err != nil {
		return nil, nil, nil, err
	}
	src, err := s.StackSourceFor(ctx, name)
	if err != nil {
		return nil, nil, nil, err
	}
	var added, removed []string
	for _, n := range clean {
		if !slices.Contains(src.AllowedSecrets, n) {
			added = append(added, n)
		}
	}
	for _, n := range src.AllowedSecrets {
		if !slices.Contains(clean, n) {
			removed = append(removed, n)
		}
	}
	envID := ""
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(environment_id, '') FROM stacks WHERE id = ?`, src.StackID).Scan(&envID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil, fmt.Errorf("gitops: reading the environment of stack %s: %w", name, err)
	}
	stackRes := secrets.ExternalResource{Type: "stack", ID: src.StackID, EnvironmentID: envID}
	var granted []string
	undo := func() {
		for _, n := range granted {
			if err := s.vault.RevokeExternalApproval(context.WithoutCancel(ctx), stackRes, n); err != nil {
				slog.Error("gitops: undoing an external approval failed", "stack", name, "ref", n, "error", err)
			}
		}
	}
	for _, n := range added {
		existed := false
		if secrets.ExternalReference(n) && s.vault != nil {
			ok, err := s.vault.ExternalApproved(ctx, stackRes, n)
			if err != nil {
				undo()
				return nil, nil, nil, fmt.Errorf("gitops: reading the approval of %s: %w", n, err)
			}
			existed = ok
		}
		if err := s.requireSecretUse(ctx, userID, n, envID, name, src.StackID); err != nil {
			undo()
			return nil, nil, nil, err
		}
		if secrets.ExternalReference(n) && !existed {
			granted = append(granted, n)
		}
	}
	for _, n := range removed {
		if !secrets.ExternalReference(n) || s.vault == nil {
			continue
		}
		if err := s.vault.RevokeExternalApproval(ctx, stackRes, n); err != nil {
			undo()
			return nil, nil, nil, fmt.Errorf("gitops: revoking %s for stack %s: %w", n, name, err)
		}
	}
	now := s.writebackNow().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`UPDATE gitops_stack_sources SET allowed_secrets = ?, allowed_secrets_seed = 0, updated_by = ?, updated_at = ? WHERE stack_id = ?`,
		encodeStringList(clean), userID, now, src.StackID); err != nil {
		undo()
		return nil, nil, nil, fmt.Errorf("gitops: saving the allowed vault secrets of stack %s: %w", name, err)
	}
	out, err := s.loadStackSource(ctx, src.StackID, name)
	return out, added, removed, err
}

// requireSecretUse refuses name unless it resolves, at the stack's scope, to a user secret the
// caller holds secrets.use on where it lives. A missing secret and a denied one look the same,
// so the route cannot be used to probe which names exist.
func (s *Service) requireSecretUse(ctx context.Context, userID, name, envID, stack, stackID string) error {
	if secrets.ExternalReference(name) {
		return s.approveListedExternal(ctx, userID, name, envID, stackID)
	}
	checker := s.rbac()
	if checker == nil {
		return &AllowedSecretDeniedError{Secret: name}
	}
	if s.vault == nil {
		return &AllowedSecretDeniedError{Secret: name}
	}
	sec, err := s.vault.VisibleSecret(ctx, name, envID, stack)
	if err != nil {
		return fmt.Errorf("gitops: looking up the vault secret %s: %w", name, err)
	}
	if sec == nil || sec.System {
		return &AllowedSecretDeniedError{Secret: name}
	}
	scopeEnv := ""
	if sec.EnvironmentID != nil {
		scopeEnv = *sec.EnvironmentID
	}
	ok, err := checker.HasPermission(ctx, userID, scopeEnv, permSecretsUse)
	if err != nil {
		return fmt.Errorf("gitops: checking secrets.use on %s: %w", name, err)
	}
	if !ok {
		return &AllowedSecretDeniedError{Secret: name}
	}
	// Listing a name is what later lets a push with no person behind it use the secret, so the
	// lister must also pass the secret's folder grants.
	err = s.vault.WithAuthorizer(checker).Authorize(ctx, secrets.AccessRequest{UserID: userID, Secret: sec, Action: secrets.ActionUse, RoleChecked: true})
	if errors.Is(err, secrets.ErrAccessDenied) {
		return &AllowedSecretDeniedError{Secret: name}
	}
	if err != nil {
		return fmt.Errorf("gitops: checking the folder grants of %s: %w", name, err)
	}
	return nil
}

// approveListedExternal lists an `ext://` reference by approving it for the stack, as the person
// listing it: the same per-source approval, on the same resource (the stack's id, in its
// environment), that a save of the stack's variables records and a deploy requires. Without
// secrets.use on the source it is refused, unless that stack already holds the approval. A push
// that later brings the reference in is saved with no person behind it, so it passes only
// because of this approval; anything never approved is refused before it is fetched.
func (s *Service) approveListedExternal(ctx context.Context, userID, name, envID, stackID string) error {
	if s.vault == nil || userID == "" || stackID == "" {
		return &AllowedSecretDeniedError{Secret: name}
	}
	if u := auth.UserFromContext(ctx); u == nil || u.ID != userID {
		ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: userID})
	}
	res := secrets.ExternalResource{Type: "stack", ID: stackID, EnvironmentID: envID}
	err := s.vault.ApproveExternalReferences(ctx, res, "${secret:"+name+"}")
	var ext *secrets.ExternalError
	switch {
	case errors.As(err, &ext):
		return &AllowedSecretDeniedError{Secret: name}
	case err != nil:
		return fmt.Errorf("gitops: approving %s for stack %s: %w", name, stackID, err)
	}
	return nil
}

// SeedAllowedSecrets runs once per Git source that existed before the allow-list did: it lists
// the references the stack's saved compose file and variables already make, so nothing that ran
// before the upgrade is refused after it. Each seeded stack is audited; a second run finds nothing.
func (s *Service) SeedAllowedSecrets(ctx context.Context) (int, error) {
	deps, err := s.writebackDeps()
	if err != nil {
		return 0, err
	}
	todo, err := s.sourcesToSeed(ctx)
	if err != nil {
		return 0, err
	}
	seeded := 0
	for _, p := range todo {
		ok, err := s.seedOne(ctx, deps, p.stackID, p.name, decodeStringList(p.allowed))
		if err != nil {
			slog.Warn("gitops: seeding the allowed vault secrets failed; retried on the next start", "stack", p.name, "error", err)
			continue
		}
		if ok {
			seeded++
		}
	}
	return seeded, nil
}

// seedOne seeds one Git source and reports whether this call did it.
func (s *Service) seedOne(ctx context.Context, deps WritebackDeps, stackID, name string, current []string) (bool, error) {
	names := slices.Clone(current)
	if name != "" {
		compose, err := deps.ComposeContent(ctx, name)
		if err != nil {
			return false, fmt.Errorf("reading the compose file: %w", err)
		}
		env, err := deps.EnvVars(ctx, name)
		if err != nil {
			return false, fmt.Errorf("reading the variables: %w", err)
		}
		texts := []string{compose}
		for _, v := range env {
			texts = append(texts, v)
		}
		for _, text := range texts {
			for _, ref := range secrets.ReferencesIn(text) {
				// Only a vault name can be listed by hand, so only one is seeded: an external or
				// malformed reference stays refused until it can be allowed deliberately.
				if secrets.ValidateName(ref) == nil && !slices.Contains(names, ref) {
					names = append(names, ref)
				}
			}
		}
	}
	sort.Strings(names)
	res, err := s.db.ExecContext(ctx,
		`UPDATE gitops_stack_sources SET allowed_secrets = ?, allowed_secrets_seed = 0 WHERE stack_id = ? AND allowed_secrets_seed = 1`,
		encodeStringList(names), stackID)
	if err != nil {
		return false, fmt.Errorf("saving the seeded list: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return false, nil
	}
	if logger := s.audit(); logger != nil {
		if err := logger.RecordContext(context.WithoutCancel(ctx), "", "mcharbor-upgrade", audit.Entry{
			Action:     "gitops.stack_source.allowed_secrets_seeded",
			Severity:   "info",
			EntityType: "stack",
			EntityID:   stackID,
			EntityName: name,
			Details:    "secrets=" + strings.Join(names, ",") + " (seeded once on upgrade from the references the stack already used)",
		}); err != nil {
			slog.Warn("gitops: auditing the seeded allowed vault secrets failed", "stack", name, "error", err)
		}
	}
	return true, nil
}

// seedPending is one Git source still marked for the one-time seed.
type seedPending struct{ stackID, allowed, name string }

// sourcesToSeed lists the Git sources the upgrade marked and nobody has seeded or saved since.
func (s *Service) sourcesToSeed(ctx context.Context) ([]seedPending, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT src.stack_id, src.allowed_secrets, COALESCE(st.name, '') FROM gitops_stack_sources src
		 LEFT JOIN stacks st ON st.id = src.stack_id WHERE src.allowed_secrets_seed = 1 LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("gitops: listing Git sources to seed: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("gitops: closing the Git sources to seed failed", "error", cerr)
		}
	}()
	var todo []seedPending
	for rows.Next() {
		var p seedPending
		if err := rows.Scan(&p.stackID, &p.allowed, &p.name); err != nil {
			return nil, fmt.Errorf("gitops: reading a Git source to seed: %w", err)
		}
		todo = append(todo, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gitops: listing Git sources to seed: %w", err)
	}
	return todo, nil
}
