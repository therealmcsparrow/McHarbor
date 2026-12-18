// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
)

// ErrNotAllowed names a `${secret:...}` reference that an allow-list does not cover.
// A repository's file may only reach the secrets its stack's Git source lists.
type ErrNotAllowed struct {
	Name string
}

func (e *ErrNotAllowed) Error() string {
	return "the reference ${secret:" + e.Name + "} is not on the allow-list"
}

// ReferencesIn returns the text inside every `${secret:...}` in value, in order and once each.
// It is broader than the resolver on purpose: a malformed or external reference is reported, and
// so is an escaped `$${secret:...}`, because Compose turns `$$` into `$` on its way to a container.
func ReferencesIn(value string) []string {
	var names []string
	for i := 0; i < len(value); {
		idx := strings.Index(value[i:], referencePrefix)
		if idx < 0 {
			break
		}
		start := i + idx
		end := strings.IndexByte(value[start:], '}')
		if end < 0 {
			break
		}
		end += start
		inner := value[start+len(referencePrefix) : end]
		if inner != "" && !slices.Contains(names, inner) {
			names = append(names, inner)
		}
		i = end + 1
	}
	return names
}

// externalReferencePattern is `ext://<source>/<path>[#field]`, the form an external secret manager
// is reached by. Whether a source exists is that feature's business; this only fixes the shape.
var externalReferencePattern = regexp.MustCompile(`^ext://[A-Za-z0-9][A-Za-z0-9._-]{0,63}/[^#\x00-\x1f{}$]+(#[^#\x00-\x1f{}$]+)?$`)

// ExternalReference reports whether ref has the external-secret shape.
func ExternalReference(ref string) bool {
	return len(ref) <= 512 && externalReferencePattern.MatchString(ref)
}

// ListableName reports whether ref can be named on an allow-list or linked: a vault name, or an
// external reference.
func ListableName(ref string) bool {
	return ValidateName(ref) == nil || ExternalReference(ref)
}

// CheckAllowed returns an *ErrNotAllowed naming the first reference in value that allowed
// does not list, or nil when every reference is listed.
func CheckAllowed(value string, allowed []string) error {
	for _, name := range ReferencesIn(value) {
		if !slices.Contains(allowed, name) {
			return &ErrNotAllowed{Name: name}
		}
	}
	return nil
}

// LinkedNames returns, per field, the names of the secrets McHarbor itself recorded resolving
// for a resource (any of resourceIDs; empty ones are skipped). Only these may be re-resolved on
// a recreate: a reference found in a container's runtime environment proves nothing.
func (s *Service) LinkedNames(ctx context.Context, resourceType string, resourceIDs ...string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, id := range resourceIDs {
		if id == "" {
			continue
		}
		if err := s.linkedNamesOf(ctx, resourceType, id, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) linkedNamesOf(ctx context.Context, resourceType, resourceID string, out map[string][]string) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT COALESCE(r.field, ''), s.name FROM secret_references r JOIN secrets s ON s.id = r.secret_id
		 WHERE r.resource_type = ? AND r.resource_id = ? LIMIT 1000`, resourceType, resourceID)
	if err != nil {
		return fmt.Errorf("reading the secret references of %s %s: %w", resourceType, resourceID, err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("closing secret reference rows failed", "error", cerr)
		}
	}()
	for rows.Next() {
		var field, name string
		if err := rows.Scan(&field, &name); err != nil {
			return fmt.Errorf("reading a secret reference of %s %s: %w", resourceType, resourceID, err)
		}
		if !slices.Contains(out[field], name) {
			out[field] = append(out[field], name)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading the secret references of %s %s: %w", resourceType, resourceID, err)
	}
	return nil
}

// VisibleSecret returns the secret name resolves to for a stack in envID, by the same
// precedence a deploy uses, or nil when none does. No value is decrypted.
func (s *Service) VisibleSecret(ctx context.Context, name, envID, stackName string) (*Secret, error) {
	scope := ResolveScope{EnvironmentID: envID, StackName: stackName}
	for _, c := range lookupCandidates(name, scope) {
		var (
			id, ciphertext string
			version        int
		)
		err := s.db.QueryRowContext(ctx, c.query, c.args...).Scan(&id, &ciphertext, &version)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("looking up secret %s: %w", name, err)
		}
		return s.ByID(ctx, id)
	}
	return nil, nil
}
