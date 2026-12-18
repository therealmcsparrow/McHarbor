// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package metrics is the contract through which other modules read what the metrics
// collector recorded for containers, without importing the metrics module.
//
// Layer: platform.
package metrics

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ContainerSample is one container's readings averaged over the window a reader asked for.
// CPUPercent is Docker's own figure, where 100 is one fully used core; MemLimit is the cgroup
// limit, or the host's memory when the container has none. Samples is how many ticks it averages.
type ContainerSample struct {
	ContainerID string
	CPUPercent  float64
	MemUsed     int64
	MemLimit    int64
	Samples     int
}

// ContainerSampler reads recorded container samples.
type ContainerSampler interface {
	// RecentContainerSamples averages each listed container's samples taken at or after since in
	// environment envID. A container with no sample in the window is absent from the result, so a
	// caller can tell "no data" from "idle".
	RecentContainerSamples(ctx context.Context, envID string, containerIDs []string, since time.Time) (map[string]ContainerSample, error)
}

// SamplerKey names the container sampler in a module plan; the metrics module provides it.
var SamplerKey = module.NewKey[ContainerSampler]("metrics.container_sampler")
