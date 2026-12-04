// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// selfUpstream names McHarbor's own container on the local environment, which is the
// address a hostname provider proxies a status page hostname to.
type selfUpstream struct {
	pool *docker.ClientPool
	port int
}

// NewSelfUpstream returns the resolver a status page hostname uses; port is the one
// McHarbor listens on inside its container. main.go passes it to AttachHostnames.
func NewSelfUpstream(pool *docker.ClientPool, port int) UpstreamResolver {
	return selfUpstream{pool: pool, port: port}
}

// Upstream reports McHarbor's container on the local environment, or ErrNoUpstream when it
// runs natively and no proxy container could reach it by name.
func (u selfUpstream) Upstream(ctx context.Context) (Upstream, error) {
	envID, err := u.pool.ResolveEnvironmentIDContext(ctx, "")
	if err != nil {
		return Upstream{}, fmt.Errorf("resolving the local environment: %w", err)
	}
	host, err := u.pool.SelfHost(ctx, envID)
	if err != nil {
		return Upstream{}, fmt.Errorf("inspecting McHarbor's own container: %w", err)
	}
	if !host.Hosted || host.Name == "" {
		return Upstream{}, ErrNoUpstream
	}
	return Upstream{EnvironmentID: envID, Target: host.Name, Port: u.port}, nil
}
