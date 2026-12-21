// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// The reasons a saved external reference no longer resolves.
const (
	// DanglingRemoved means the source it names was deleted.
	DanglingRemoved = "removed"
	// DanglingRenamed means the source it names was renamed, so the saved text names the old name.
	DanglingRenamed = "renamed"
	// DanglingReapprove means a source with that name exists again, but the approval went with the old one.
	DanglingReapprove = "reapprove"
)

// DanglingRef is one resource that saved a reference its source can no longer serve, so its next
// deploy fails. It carries the reference text and the resource, never a value.
type DanglingRef struct {
	Source        string `json:"source"`
	Ref           string `json:"ref"`
	Reason        string `json:"reason"`
	ResourceType  string `json:"resourceType"`
	ResourceID    string `json:"resourceId"`
	ResourceName  string `json:"resourceName,omitempty"`
	EnvironmentID string `json:"environmentId,omitempty"`
	RemovedAt     string `json:"removedAt,omitempty"`
}

// Dangling lists the references that name a removed or renamed source. Removal is read from
// secret_source_orphans, which Delete fills from the approvals it drops; a rename is read from the
// approvals themselves, whose saved reference text still names the old name.
func (s *SourceStore) Dangling(ctx context.Context) ([]DanglingRef, error) {
	out := []DanglingRef{}
	orphans, err := s.db.QueryContext(ctx, `SELECT o.source_name, o.ref, o.resource_type, o.resource_id, o.environment_id, o.removed_at,
		EXISTS (SELECT 1 FROM secret_sources s WHERE s.name = o.source_name)
		FROM secret_source_orphans o ORDER BY o.removed_at DESC, o.ref LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing references to removed external sources: %w", err)
	}
	defer orphans.Close() //nolint:errcheck // a close failure after a full read changes nothing
	for orphans.Next() {
		var d DanglingRef
		var exists bool
		if err := orphans.Scan(&d.Source, &d.Ref, &d.ResourceType, &d.ResourceID, &d.EnvironmentID, &d.RemovedAt, &exists); err != nil {
			return nil, fmt.Errorf("scanning a removed-source reference: %w", err)
		}
		d.Reason = DanglingRemoved
		if exists {
			d.Reason = DanglingReapprove
		}
		out = append(out, d)
	}
	if err := orphans.Err(); err != nil {
		return nil, fmt.Errorf("reading removed-source references: %w", err)
	}

	approvals, err := s.db.QueryContext(ctx, `SELECT s.id, s.name, a.ref, a.resource_type, a.resource_id, a.environment_id
		FROM secret_source_approvals a JOIN secret_sources s ON s.id = a.source_id ORDER BY a.ref LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing external approvals: %w", err)
	}
	defer approvals.Close() //nolint:errcheck // a close failure after a full read changes nothing
	for approvals.Next() {
		var id, name string
		var d DanglingRef
		if err := approvals.Scan(&id, &name, &d.Ref, &d.ResourceType, &d.ResourceID, &d.EnvironmentID); err != nil {
			return nil, fmt.Errorf("scanning an external approval: %w", err)
		}
		ref, ok := coresecrets.ParseExternalRef(d.Ref)
		if !ok || ref.Source == name || ref.Source == id {
			continue
		}
		d.Source, d.Reason = ref.Source, DanglingRenamed
		out = append(out, d)
	}
	if err := approvals.Err(); err != nil {
		return nil, fmt.Errorf("reading external approvals: %w", err)
	}
	return s.nameResources(ctx, out)
}

// nameResources fills ResourceName for the stacks among rows, which is the one resource type whose
// name the vault can read; any other type keeps its id.
func (s *SourceStore) nameResources(ctx context.Context, rows []DanglingRef) ([]DanglingRef, error) {
	names := map[string]string{}
	for _, r := range rows {
		if r.ResourceType != "stack" {
			continue
		}
		if _, seen := names[r.ResourceID]; seen {
			continue
		}
		var name string
		if err := s.db.QueryRowContext(ctx, `SELECT name FROM stacks WHERE id = ? LIMIT 1`, r.ResourceID).Scan(&name); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("naming a stack that holds a removed-source reference: %w", err)
		}
		names[r.ResourceID] = name
	}
	for i := range rows {
		if rows[i].ResourceType == "stack" {
			rows[i].ResourceName = names[rows[i].ResourceID]
		}
	}
	return rows, nil
}

// HandleSourceDangling lists the references whose source was removed or renamed, for the secrets
// report and for an operator checking what a deploy will fail on.
// GET /api/secrets/sources/dangling
func (s *sourcesHandler) HandleSourceDangling(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	rows, err := s.store.Dangling(r.Context())
	if err != nil {
		s.respondSourceError(w, r, "listing references to removed external sources", err, ErrSecretSourceListFailed)
		return
	}
	response.OK(w, rows)
}
