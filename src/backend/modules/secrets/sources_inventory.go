// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// SourceUsage is what one source holds in this installation: how many values it copied into the
// vault's copy table, when the newest copy was made, and how many resource approvals name it.
type SourceUsage struct {
	Copies       int    `json:"copies"`
	LastSyncedAt string `json:"lastSyncedAt,omitempty"`
	Approvals    int    `json:"approvals"`
}

// SourceInventoryRow is one line of the external-source inventory the reporting plugin reads:
// the source's configuration and last test next to what it holds. It never carries a value or a login.
type SourceInventoryRow struct {
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	ProviderType    string      `json:"providerType"`
	Mode            string      `json:"mode"`
	CacheTTLSeconds int         `json:"cacheTtlSeconds"`
	EnvironmentID   string      `json:"environmentId,omitempty"`
	LastTestAt      string      `json:"lastTestAt,omitempty"`
	LastTestOK      *bool       `json:"lastTestOk,omitempty"`
	LastTestCode    string      `json:"lastTestCode,omitempty"`
	Available       bool        `json:"available"`
	Usage           SourceUsage `json:"usage"`
}

// Usage returns each source's copy and approval counts keyed by source id, in one pass per table.
func (s *SourceStore) Usage(ctx context.Context) (map[string]SourceUsage, error) {
	out := map[string]SourceUsage{}
	rows, err := s.db.QueryContext(ctx, `SELECT source_id, COUNT(*), COALESCE(MAX(synced_at), '') FROM secret_source_copies GROUP BY source_id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("counting external copies: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	for rows.Next() {
		var id string
		var u SourceUsage
		if err := rows.Scan(&id, &u.Copies, &u.LastSyncedAt); err != nil {
			return nil, fmt.Errorf("scanning external copy counts: %w", err)
		}
		out[id] = u
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading external copy counts: %w", err)
	}
	approvals, err := s.db.QueryContext(ctx, `SELECT source_id, COUNT(*) FROM secret_source_approvals GROUP BY source_id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("counting external approvals: %w", err)
	}
	defer approvals.Close() //nolint:errcheck // a close failure after a full read changes nothing
	for approvals.Next() {
		var id string
		var n int
		if err := approvals.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("scanning external approval counts: %w", err)
		}
		u := out[id]
		u.Approvals = n
		out[id] = u
	}
	if err := approvals.Err(); err != nil {
		return nil, fmt.Errorf("reading external approval counts: %w", err)
	}
	return out, nil
}

// HandleSourceInventory lists the sources the caller may view with what each holds, for reports.
// GET /api/secrets/sources/inventory
func (s *sourcesHandler) HandleSourceInventory(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	list, err := s.store.List(r.Context())
	if err != nil {
		s.respondSourceError(w, r, "listing external sources", err, ErrSecretSourceListFailed)
		return
	}
	usage, err := s.store.Usage(r.Context())
	if err != nil {
		s.respondSourceError(w, r, "counting external source usage", err, ErrSecretSourceListFailed)
		return
	}
	out := make([]SourceInventoryRow, 0, len(list))
	for i := range list {
		src := &list[i]
		if !s.fetcher.holds(r.Context(), user.ID, src, rbac.PermSecretsView) {
			continue
		}
		s.available(src)
		row := SourceInventoryRow{
			ID: src.ID, Name: src.Name, ProviderType: src.ProviderType, Mode: src.Mode,
			CacheTTLSeconds: src.CacheTTLSeconds, EnvironmentID: src.envID(), LastTestOK: src.LastTestOK,
			LastTestCode: src.LastTestCode, Available: src.Available, Usage: usage[src.ID],
		}
		if src.LastTestAt != nil {
			row.LastTestAt = *src.LastTestAt
		}
		out = append(out, row)
	}
	response.OK(w, out)
}
