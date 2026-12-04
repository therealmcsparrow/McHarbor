// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"database/sql"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
)

// thresholdProvider is what Service offers for the dashboard colour.
type thresholdProvider interface {
	HostFSThresholds(ctx context.Context, envID string) (warning, critical float64, err error)
}

// hostFSThresholds adapts the rule thresholds to the alerting contract's ThresholdSource.
type hostFSThresholds struct{ src thresholdProvider }

// HostFSThresholds returns 0/0 on a lookup error, which metrics reads as "use the 85/95 defaults".
func (h hostFSThresholds) HostFSThresholds(ctx context.Context, envID string) (warning, critical float64) {
	w, c, err := h.src.HostFSThresholds(ctx, envID)
	if err != nil {
		return 0, 0
	}
	return w, c
}

// WireHostFSThresholds hands svc's disk rule thresholds to set (the metrics module's
// setter), so the dashboard disk colour follows the edited alert rules.
func WireHostFSThresholds(svc *Service, set func(alertingc.ThresholdSource)) {
	set(hostFSThresholds{src: svc})
}

// NewEngineDeps assembles the engine's sources: metrics answers container, host and disk
// reads, containers the container state, and systemInfo the Docker storage metadata.
// db is read-only for every table the engine does not own.
func NewEngineDeps(db *sql.DB, metrics interface {
	MetricsSource
	HostFSSource
	HostFSHealthSource
}, containers ContainerSource, systemInfo SystemInfoSource) EngineDeps {
	return EngineDeps{
		Metrics:      metrics,
		HostFS:       metrics,
		HostFSHealth: metrics,
		Containers:   containers,
		SystemInfo:   systemInfo,
		DB:           db,
	}
}
