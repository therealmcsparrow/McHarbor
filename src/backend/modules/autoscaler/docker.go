// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdkclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// dockerReplicas lists a service's running containers through the environment's Docker client,
// which reaches agent environments through the agent transport.
type dockerReplicas struct{ pool *docker.ClientPool }

var _ ReplicaLister = dockerReplicas{}

// Running returns the running containers compose started for project's service.
func (d dockerReplicas) Running(ctx context.Context, envID, project, service string) ([]Replica, error) {
	cli, err := d.pool.GetContext(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("getting the Docker client: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := cli.ContainerList(ctx, sdkclient.ContainerListOptions{
		Limit: 1000,
		Filters: make(sdkclient.Filters).
			Add("label", "com.docker.compose.project="+project).
			Add("label", "com.docker.compose.service="+service),
	})
	if err != nil {
		return nil, fmt.Errorf("listing replicas: %w", err)
	}
	out := make([]Replica, 0, len(res.Items))
	for _, c := range res.Items {
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, Replica{ID: c.ID, Name: name})
	}
	return out, nil
}
