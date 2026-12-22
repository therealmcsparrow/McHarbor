// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// countVisibleStacks replaces each environment's stack count by the number of stacks userID may
// see there, so the figure matches their Stacks page. A failed lookup leaves the count out.
func (h *Handler) countVisibleStacks(ctx context.Context, userID string, envs []Environment) {
	names, err := h.service.stackNamesByEnv(ctx)
	if err != nil {
		h.app.Logger.Warn("environments: counting stacks failed", "error", err)
	}
	for i := range envs {
		envs[i].StackCount = nil
		if err != nil {
			continue
		}
		seen, verr := h.app.RBACService.VisibleStackNames(ctx, userID, envs[i].ID, rbac.PermStacksView, names[envs[i].ID])
		if verr != nil {
			h.app.Logger.Warn("environments: stack permission check failed", "env", envs[i].ID, "error", verr)
			continue
		}
		n := len(seen)
		envs[i].StackCount = &n
	}
}

func (s *Service) stackNamesByEnv(ctx context.Context) (map[string][]string, error) {
	// No LIMIT: a count over a truncated list would be silently wrong; the rows are two short columns.
	rows, err := s.db.QueryContext(ctx, `SELECT environment_id, name FROM stacks WHERE environment_id IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("listing stacks: %w", err)
	}
	defer func() { logCloseErr(rows.Close()) }()
	out := map[string][]string{}
	for rows.Next() {
		var env, name string
		if err := rows.Scan(&env, &name); err != nil {
			return nil, fmt.Errorf("scanning stack: %w", err)
		}
		out[env] = append(out[env], name)
	}
	return out, rows.Err()
}
