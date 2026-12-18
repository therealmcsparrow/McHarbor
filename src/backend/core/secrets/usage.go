// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// UnusedAfter is how long a secret with no references may go unread before the vault calls it
// unused. It matches the 90 days the hygiene report already treats as stale.
const UnusedAfter = 90 * 24 * time.Hour

// usageLinkTypeRe bounds a link:* resource type to the table names links are written under.
var usageLinkTypeRe = regexp.MustCompile(`^link:[a-z][a-z0-9_]{0,63}$`)

// ValidUsageResourceType is the allow-list of resource types the usage route accepts: the
// resolver's own types plus credential links. Anything else is refused before it reaches SQL.
func ValidUsageResourceType(resourceType string) bool {
	switch resourceType {
	case "stack", "container", "workflow", "module":
		return true
	}
	return usageLinkTypeRe.MatchString(resourceType)
}

// Usage is one secret a resource uses, seen from the resource: name, scope, field and whether
// the resource still runs an older version. Names only; there is no value field.
type Usage struct {
	SecretID       string  `json:"secretId"`
	Name           string  `json:"name"`
	Scope          string  `json:"scope"`
	Field          *string `json:"field,omitempty"`
	AppliedVersion int     `json:"appliedVersion"`
	CurrentVersion int     `json:"currentVersion"`
	Stale          bool    `json:"stale"`
}

// UsageOf lists the secrets one resource references. A non-empty envID keeps the references
// recorded in that environment, so one stack name in two environments stays two answers; a
// reference with no environment recorded matches only when its secret is global, because a
// global secret is the one thing every environment may see.
func (s *Service) UsageOf(ctx context.Context, resourceType, resourceID, envID string) ([]Usage, error) {
	query := `
		SELECT s.id, s.name, s.scope, r.field, r.applied_version, s.version
		FROM secret_references r
		JOIN secrets s ON s.id = r.secret_id
		WHERE r.resource_type = ? AND r.resource_id = ?`
	args := []any{resourceType, resourceID}
	if envID != "" {
		query += " AND (r.environment_id = ? OR (r.environment_id IS NULL AND s.scope = ?))"
		args = append(args, envID, ScopeGlobal)
	}
	query += " ORDER BY s.name, r.field LIMIT 1000"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing secret usage: %w", err)
	}
	defer closeRows(rows)

	link := strings.HasPrefix(resourceType, linkResourcePrefix)
	out := []Usage{}
	for rows.Next() {
		var u Usage
		var field sql.NullString
		if err := rows.Scan(&u.SecretID, &u.Name, &u.Scope, &field, &u.AppliedVersion, &u.CurrentVersion); err != nil {
			return nil, fmt.Errorf("scanning secret usage: %w", err)
		}
		if field.Valid && field.String != "" {
			u.Field = &field.String
		}
		// A link reads the live value on every use, so it is never stale.
		u.Stale = !link && u.AppliedVersion < u.CurrentVersion
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating secret usage: %w", err)
	}
	return out, nil
}

// unusedCutoff is the last_used_at below which an unreferenced secret counts as unused.
func unusedCutoff(now time.Time) string {
	return now.UTC().Add(-UnusedAfter).Format(time.RFC3339)
}

// markUnused sets the Unused badge from the same rule the list filter applies in SQL.
func markUnused(sec *Secret, cutoff string) {
	sec.Unused = sec.ReferenceCount == 0 && (sec.LastUsedAt == nil || *sec.LastUsedAt < cutoff)
}
