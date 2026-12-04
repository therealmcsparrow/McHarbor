// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"database/sql"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// Recreator recreates a container and answers only the replacement's ID, which is all
// a config restore needs; container_backups takes it through its own ContainerRecreator.
type Recreator struct {
	svc *Service
}

// NewRecreator builds the recreate bridge for config restores. A restore recreates a
// container from its stored Config.Env, which can carry ${secret:NAME}, so it needs the
// encryption service to build a resolver.
func NewRecreator(pool *docker.ClientPool, db *sql.DB, dataDir string, enc *encryption.Service) Recreator {
	return Recreator{svc: NewService(pool, db, dataDir, enc)}
}

// Recreate recreates containerID with req and returns the new container's ID.
func (r Recreator) Recreate(ctx context.Context, envID, containerID string, req docker.RecreateRequest) (string, error) {
	resp, err := r.svc.Recreate(ctx, envID, containerID, req)
	if err != nil {
		return "", err
	}
	return resp.ID, nil
}
