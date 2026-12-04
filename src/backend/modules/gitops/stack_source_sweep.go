// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// SweepOrphanedStackSources deletes write-back links whose stack no longer exists.
// gitops_stack_sources has no foreign key to stacks (MSSQL refuses the second cascade
// path), and the stacks module deletes from several places, so the scheduler sweeps
// instead of every delete site having to know this table exists.
func (s *Service) SweepOrphanedStackSources(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM gitops_stack_sources
		 WHERE NOT EXISTS (SELECT 1 FROM stacks st WHERE st.id = gitops_stack_sources.stack_id)`)
	if err != nil {
		return 0, fmt.Errorf("gitops: sweeping orphaned stack sources: %w", err)
	}
	return db.RowsAffected(res), nil
}
