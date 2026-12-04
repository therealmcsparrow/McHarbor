// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"database/sql"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
)

// MetricSample is the normalized container metric snapshot the metrics module feeds the engine.
type MetricSample = alertingc.MetricSample

// HostMetrics is the host-level reading the host source alerts on.
type HostMetrics = alertingc.HostMetrics

// HostFSUsage is one host filesystem reading, taken without asking the Docker daemon.
type HostFSUsage = alertingc.HostFSUsage

// HostFSMount is one mounted filesystem of a HostFSUsage.
type HostFSMount = alertingc.HostFSMount

// HostFSHealth is whether the disk figure for a host can be trusted right now.
type HostFSHealth = alertingc.HostFSHealth

// ContainerSummary is the normalized container list item the containers module feeds the engine.
type ContainerSummary = alertingc.ContainerSummary

// ContainerHealth is the healthcheck verdict from inspect, in Docker's own vocabulary.
type ContainerHealth = alertingc.ContainerHealth

// ContainerInspectState is the per-container state the container source alerts on.
type ContainerInspectState = alertingc.ContainerInspectState

// ContainerInspect is the minimal inspect payload the engine reads.
type ContainerInspect = alertingc.ContainerInspect

// SystemInfo is the Docker daemon storage metadata disk alerts read.
type SystemInfo = alertingc.SystemInfo

// ImageUpdateCheck is one image update result.
type ImageUpdateCheck = alertingc.ImageUpdateCheck

// MetricsSource is what the metrics module answers: container and host metrics.
type MetricsSource = alertingc.MetricsSource

// ContainerSource is what the containers module answers: list, inspect and image updates.
type ContainerSource = alertingc.ContainerSource

// SystemInfoSource is what the docker_info module answers for disk alerts.
type SystemInfoSource = alertingc.SystemInfoSource

// HostFSSource reads host filesystem usage without Docker, so a wedged daemon cannot hide a full disk.
type HostFSSource = alertingc.HostFSSource

// HostFSHealthSource reports how fresh the last good host filesystem reading is.
type HostFSHealthSource = alertingc.HostFSHealthSource

// Host filesystem freshness states.
const (
	HostFSStateOK          = alertingc.HostFSStateOK
	HostFSStateStale       = alertingc.HostFSStateStale
	HostFSStateUnknown     = alertingc.HostFSStateUnknown
	HostFSStateUnsupported = alertingc.HostFSStateUnsupported
)

// EngineDeps supplies runtime dependencies without coupling the alerts module
// directly to sibling feature packages.
//
// DB is read-only from the alert engine's perspective apart from its
// own tables: the platform source queries backup runs, scans, workflow
// runs and audit rows that other modules own, and never writes to them.
type EngineDeps struct {
	Metrics    MetricsSource
	Containers ContainerSource
	SystemInfo SystemInfoSource
	DB         *sql.DB

	// HostFS and HostFSHealth are optional; nil makes the disk conditions
	// that need them report an error, which the engine reads as "skip".
	HostFS       HostFSSource
	HostFSHealth HostFSHealthSource
}
