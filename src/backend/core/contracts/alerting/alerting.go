// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package alerting is the contract between the alert engine and the modules it reads:
// metrics, containers and Docker system info feed it, and it hands the metrics module
// its disk thresholds back. Neither side imports the other.
//
// Layer: platform.
package alerting

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// MetricSample is the alert engine's normalized container metric snapshot.
type MetricSample struct {
	ID         string
	Name       string
	CPUPercent float64
	MemPercent float64
}

// HostMetrics contains the host-level data the host source alerts on.
//
// Everything here already exists on metrics.HostMetricsResponse; the
// metrics module maps it across, so the alerts module keeps no
// dependency on the metrics package.
type HostMetrics struct {
	CPUPercent float64
	MemPercent float64
	Load1      float64
	Load5      float64
	Load15     float64
	MemTotal   int64
	DiskTotal  int64
}

// HostFSUsage is one reading of the filesystem under a host, taken without
// asking the Docker daemon.
type HostFSUsage struct {
	Path  string
	Total int64
	Used  int64
	// Mounts is every other real filesystem on the host; each becomes its own
	// subject on host_fs_percent, so a full data disk alerts while / is fine.
	Mounts []HostFSMount
}

// HostFSMount is one mounted filesystem's reading.
type HostFSMount struct {
	Path   string
	FSType string
	Total  int64
	Used   int64
}

// Host filesystem freshness states; the metrics module's HostFSState values are the same strings.
const (
	HostFSStateOK          = "ok"
	HostFSStateStale       = "stale"
	HostFSStateUnknown     = "unknown"
	HostFSStateUnsupported = "unsupported"
)

// HostFSHealth says whether the disk figure for a host can be trusted right now.
type HostFSHealth struct {
	State    string
	LastSeen time.Time
	Reason   string
}

// ContainerSummary is the alert engine's normalized container list item.
type ContainerSummary struct {
	ID    string
	Names []string
	State string
}

// ContainerHealth carries the healthcheck verdict from inspect.
// Status is Docker's own vocabulary: "starting", "healthy",
// "unhealthy", or empty when the image declares no healthcheck.
type ContainerHealth struct {
	Status string
}

// ContainerInspectState carries the per-container state the container
// source alerts on.
type ContainerInspectState struct {
	FinishedAt string
	StartedAt  string
	ExitCode   int
	OOMKilled  bool
	Health     *ContainerHealth
}

// ContainerInspect is the minimal container inspect payload needed by alerts.
type ContainerInspect struct {
	State        *ContainerInspectState
	RestartCount int
}

// SystemInfo carries the Docker daemon storage metadata needed by disk alerts.
type SystemInfo struct {
	DriverStatus [][]string
}

// ImageUpdateCheck represents a single image update result.
type ImageUpdateCheck struct {
	ContainerID     string
	ContainerName   string
	CurrentDigest   string
	RemoteDigest    string
	UpdateAvailable bool
}

// MetricsSource loads host and container metrics for alert evaluation.
type MetricsSource interface {
	AllContainerStats(context.Context, string) ([]MetricSample, error)
	HostInfo(context.Context, string) (*HostMetrics, error)
}

// ContainerSource loads container state used by alert evaluation.
type ContainerSource interface {
	ListContainers(context.Context, string, bool) ([]ContainerSummary, error)
	InspectContainer(context.Context, string, string) (*ContainerInspect, error)
	CheckImageUpdates(context.Context, string, []string) ([]ImageUpdateCheck, error)
}

// SystemInfoSource loads Docker daemon details for disk alerts.
type SystemInfoSource interface {
	SystemInfo(context.Context, string) (*SystemInfo, error)
}

// HostFSSource reads the host filesystem usage of an environment without
// calling Docker, so a wedged daemon cannot hide a full disk.
type HostFSSource interface {
	HostFS(context.Context, string) (HostFSUsage, error)
}

// HostFSHealthSource reports how fresh the last good host filesystem reading is.
type HostFSHealthSource interface {
	HostFSHealth(context.Context, string) (HostFSHealth, error)
}

// ThresholdSource gives the metrics module the warning and critical disk thresholds the
// alert rules carry, so the dashboard's disk colour follows the edited rules. 0/0 means
// "use the defaults".
type ThresholdSource interface {
	HostFSThresholds(ctx context.Context, envID string) (warning, critical float64)
}

// Key names the alert engine's metric source in a module plan; main.go builds it from the metrics module.
var Key = module.NewKey[MetricsSource]("alerting.metrics")

// ThresholdsKey names the rule thresholds in a module plan; main.go builds them from the alerts module.
var ThresholdsKey = module.NewKey[ThresholdSource]("alerting.thresholds")
