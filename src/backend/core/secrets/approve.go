// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// ReferenceTarget is the stored resource a `${secret:NAME}` is saved on: the type and id its
// deploy or run resolves under, and the scope (environment, stack) the name is looked up in.
type ReferenceTarget struct {
	Type, ID, EnvironmentID, StackName string
	// Name is what the vault's "used by" list shows; the id stands in when it is empty.
	Name string
	// AllowList is a stack's Git allow-list. A save with no person behind it (a GitOps push)
	// records a vault name on it as the system: someone holding secrets.use listed it already.
	AllowList []string
	// AnyEnvironment says a run supplies the environment when EnvironmentID is empty (a workflow
	// node with none of its own), so a name is checked and recorded for every secret it can reach.
	AnyEnvironment bool
}

// ReferenceDeniedError refuses a vault reference that is not recorded for a resource's field and
// that the caller may not record. A missing secret, a host-managed one and a denial look the same,
// so a save cannot probe which names exist.
type ReferenceDeniedError struct {
	Field, Name string
}

func (e *ReferenceDeniedError) Error() string {
	return fmt.Sprintf("%s references the vault secret %s, which is not approved here: saving it needs secrets.use on that secret", e.Field, e.Name)
}

// pendingReference is one vault reference a save may record once every check has passed.
type pendingReference struct {
	field string
	sec   *Secret
}

// ApproveReferences checks every reference in fields at save: an ext:// one goes to its source's
// approval; a vault name needs secrets.use where it lives unless already linked to res and field.
// A field whose value equals stored[field] is unchanged, so a denial there is no refusal: it stays
// unrecorded, as it was. Nothing is recorded unless the whole save passes.
func (s *Service) ApproveReferences(ctx context.Context, res ReferenceTarget, fields, stored map[string]string) error {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var pending []pendingReference
	values := make([]string, 0, len(keys))
	for _, field := range keys {
		value := fields[field]
		values = append(values, value)
		prev, had := stored[field]
		unchanged := had && prev == value
		for _, name := range ReferencesIn(value) {
			if ValidateName(name) != nil {
				// An ext:// reference is approved below; any other text is not a vault name and
				// the resolver passes it through as written.
				continue
			}
			secs, err := s.checkReference(ctx, res, field, name)
			var denied *ReferenceDeniedError
			if errors.As(err, &denied) && unchanged {
				continue
			}
			if err != nil {
				return err
			}
			for _, sec := range secs {
				pending = append(pending, pendingReference{field: field, sec: sec})
			}
		}
	}
	if err := s.ApproveExternalReferences(ctx, ExternalResource{Type: res.Type, ID: res.ID, EnvironmentID: res.EnvironmentID}, values...); err != nil {
		return err
	}
	for _, p := range pending {
		if err := s.recordReference(ctx, res, p.field, p.sec); err != nil {
			return err
		}
		noteLinked(ctx, p.field+"="+p.sec.Name)
	}
	return nil
}

// checkReference decides one vault name in one field. It returns the secrets to record when the
// caller approves new links, none when every link is already recorded, or a *ReferenceDeniedError.
// With AnyEnvironment there may be several candidates: each one the caller may use is recorded,
// and the save passes when at least one is recorded or recordable.
func (s *Service) checkReference(ctx context.Context, res ReferenceTarget, field, name string) ([]*Secret, error) {
	denied := &ReferenceDeniedError{Field: field, Name: name}
	candidates, err := s.referenceCandidates(ctx, res, name)
	if err != nil {
		return nil, err
	}
	user := auth.UserFromContext(ctx)
	var record []*Secret
	usable := false
	// bounded by the secrets one name resolves to across the environments
	for _, sec := range candidates {
		linked, err := s.referenceRecorded(ctx, res.Type, res.ID, field, sec.ID)
		if err != nil {
			return nil, err
		}
		if linked {
			usable = true
			continue
		}
		ok, err := s.mayRecord(ctx, user, res, name, sec)
		if err != nil {
			return nil, err
		}
		if ok {
			usable = true
			record = append(record, sec)
		}
	}
	if !usable {
		return nil, denied
	}
	return record, nil
}

// mayRecord reports whether the save in ctx may record sec: a signed-in caller Authorize lets use
// it (secrets.use at the secret's scope, and the use grant of every restricted folder on its path),
// or, with no person behind the save, a name on the stack's allow-list.
func (s *Service) mayRecord(ctx context.Context, user *auth.User, res ReferenceTarget, name string, sec *Secret) (bool, error) {
	if user == nil {
		return slices.Contains(res.AllowList, name), nil
	}
	if err := s.Authorize(ctx, AccessRequest{UserID: user.ID, Secret: sec, Action: ActionUse}); err != nil {
		if errors.Is(err, ErrLinkScopeDenied) || errors.Is(err, ErrAccessDenied) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// referenceCandidates lists the user secrets name can resolve to for res, host-managed ones left
// out. Normally that is the one the resolver picks at res's scope. With AnyEnvironment and no
// environment of its own, the run supplies the environment, so every environment's secret of that
// name is a candidate, and so is the global (or application) one the others fall back to.
func (s *Service) referenceCandidates(ctx context.Context, res ReferenceTarget, name string) ([]*Secret, error) {
	var out []*Secret
	sec, err := s.VisibleSecret(ctx, name, res.EnvironmentID, res.StackName)
	if err != nil {
		return nil, err
	}
	if sec != nil && !sec.System {
		out = append(out, sec)
	}
	if !res.AnyEnvironment || res.EnvironmentID != "" {
		return out, nil
	}
	ids, err := s.environmentSecretIDs(ctx, name)
	if err != nil {
		return nil, err
	}
	// bounded by the environments holding a secret of this name
	for _, id := range ids {
		env, err := s.ByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if !env.System {
			out = append(out, env)
		}
	}
	return out, nil
}

// environmentSecretIDs lists the environment-scoped secrets called name, in every environment.
func (s *Service) environmentSecretIDs(ctx context.Context, name string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM secrets WHERE name = ? AND scope = 'environment' ORDER BY id LIMIT 1000`, name)
	if err != nil {
		return nil, fmt.Errorf("listing the environment secrets called %s: %w", name, err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("closing secret rows failed", "error", cerr)
		}
	}()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reading an environment secret called %s: %w", name, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing the environment secrets called %s: %w", name, err)
	}
	return ids, nil
}

// referenceRecorded reports whether res's field holds a recorded row for exactly secretID, so a
// different secret behind the same name (a new stack- or environment-scoped one) is not covered.
func (s *Service) referenceRecorded(ctx context.Context, resourceType, resourceID, field, secretID string) (bool, error) {
	if resourceType == "" || resourceID == "" {
		return false, nil
	}
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM secret_references WHERE resource_type = ? AND resource_id = ? AND COALESCE(field, '') = ? AND secret_id = ? LIMIT 1`,
		resourceType, resourceID, field, secretID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the secret references of %s %s: %w", resourceType, resourceID, err)
	}
	return true, nil
}

// recordReference writes the link a save approved. Its applied version is 0: nothing has run with
// the value yet, so the impact list reports the resource stale until its next deploy or run.
func (s *Service) recordReference(ctx context.Context, res ReferenceTarget, field string, sec *Secret) error {
	name := res.Name
	if name == "" {
		name = res.ID
	}
	ref := SecretReference{SecretID: sec.ID, ResourceType: res.Type, ResourceID: res.ID, ResourceName: &name, Field: &field}
	if res.EnvironmentID != "" {
		env := res.EnvironmentID
		ref.EnvironmentID = &env
	}
	return s.TouchReference(ctx, ref)
}

// RecordExistingReferences records, without a permission check, every vault reference in fields
// that resolves at res's scope today. It is the one-time upgrade seed's half, run with no person
// behind it; it returns the `FIELD=NAME` pairs it recorded. A name that resolves to nothing, or to
// a host-managed secret, is skipped: it needs one save by someone holding secrets.use.
func (s *Service) RecordExistingReferences(ctx context.Context, res ReferenceTarget, fields map[string]string) ([]string, error) {
	var recorded []string
	for field, value := range fields {
		for _, name := range ReferencesIn(value) {
			if ValidateName(name) != nil {
				continue
			}
			candidates, err := s.referenceCandidates(ctx, res, name)
			if err != nil {
				return recorded, err
			}
			fresh := false
			for _, sec := range candidates {
				linked, err := s.referenceRecorded(ctx, res.Type, res.ID, field, sec.ID)
				if err != nil {
					return recorded, err
				}
				if linked {
					continue
				}
				if err := s.recordReference(ctx, res, field, sec); err != nil {
					return recorded, err
				}
				fresh = true
			}
			if fresh {
				recorded = append(recorded, field+"="+name)
			}
		}
	}
	sort.Strings(recorded)
	return recorded, nil
}

// checkLinkedOnly refuses a vault reference a LinkedOnly resolve finds no recorded row for.
func (s *Service) checkLinkedOnly(ctx context.Context, scope ResolveScope, field, name, secretID string) error {
	ok, err := s.referenceRecorded(ctx, scope.ResourceType, scope.ResourceID, field, secretID)
	if err != nil {
		return err
	}
	if !ok {
		return &ReferenceDeniedError{Field: field, Name: name}
	}
	return nil
}

// WithAuthorizer returns a copy of s that answers secrets.use through a, for a module that built
// its vault before the RBAC service was at hand.
func (s *Service) WithAuthorizer(a Authorizer) *Service {
	cp := *s
	cp.auth = a
	return &cp
}

// LinkedSet collects the `FIELD=NAME` links one save recorded, for that save's audit details.
type LinkedSet struct {
	mu    sync.Mutex
	names []string
}

// Names returns the recorded links in order, each once.
func (l *LinkedSet) Names() []string {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.names)
}

// String is the audit form: `secrets_linked=A=X,B=Y`, or "" when the save linked nothing.
func (l *LinkedSet) String() string {
	names := l.Names()
	if len(names) == 0 {
		return ""
	}
	return "secrets_linked=" + strings.Join(names, ",")
}

type linkedSetKey struct{}

// CollectLinks returns a context whose saves report the links they record into the returned set,
// so a handler can name them in its audit entry without every service returning them.
func CollectLinks(ctx context.Context) (context.Context, *LinkedSet) {
	set := &LinkedSet{}
	return context.WithValue(ctx, linkedSetKey{}, set), set
}

func noteLinked(ctx context.Context, link string) {
	set, _ := ctx.Value(linkedSetKey{}).(*LinkedSet)
	set.Add(link)
}

// Add records one `FIELD=NAME` link, once; a nil set ignores it.
func (l *LinkedSet) Add(link string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !slices.Contains(l.names, link) {
		l.names = append(l.names, link)
	}
}
