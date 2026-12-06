// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	backupc "github.com/therealmcsparrow/mcharbor/core/contracts/backup"
)

type planLookup struct {
	db *sql.DB
}

// NewPlanLookup answers the data-root move's "does this container have a backup plan"
// question from container_backup_plans, preferring a scheduled plan over a paused one.
func NewPlanLookup(db *sql.DB) backupc.PlanLookup {
	return planLookup{db: db}
}

// PlanFor returns the plan covering containerID on envID; an empty id or no row is "no plan".
func (l planLookup) PlanFor(ctx context.Context, envID, containerID string) (string, bool, error) {
	if envID == "" || containerID == "" {
		return "", false, nil
	}
	var id string
	err := l.db.QueryRowContext(ctx, `SELECT id FROM container_backup_plans
		WHERE environment_id = ? AND container_id = ?
		ORDER BY enabled DESC, created_at ASC, id ASC LIMIT 1`, envID, containerID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("looking up the backup plan of container %s: %w", containerID, err)
	}
	return id, true, nil
}
