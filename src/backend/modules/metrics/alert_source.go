// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"context"
	"database/sql"
	"fmt"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// hostFSReader is the slice of Service the disk readings need.
type hostFSReader interface {
	HostFS(ctx context.Context, envID string) (HostFSUsage, error)
	HostFSStatus(ctx context.Context, envID string) (HostFSStatus, error)
}

// AlertSource answers the alert engine's metric, host filesystem and freshness reads
// in the alerting contract's shapes, so the alerts module never imports this one.
type AlertSource struct {
	svc *Service
	fs  hostFSReader
}

// NewAlertSource builds the alert engine's view of this module over an agent-aware service.
func NewAlertSource(db *sql.DB, dockerPool *docker.ClientPool, agentPool *coreagent.AgentPool) *AlertSource {
	svc := NewServiceWithAgent(dockerPool, agentPool).WithDB(db)
	return &AlertSource{svc: svc, fs: svc}
}

// AllContainerStats returns the engine's normalized container metric snapshot.
func (a *AlertSource) AllContainerStats(ctx context.Context, envID string) ([]alertingc.MetricSample, error) {
	stats, err := a.svc.AllContainerStats(ctx, envID)
	if err != nil {
		return nil, err
	}

	items := make([]alertingc.MetricSample, 0, len(stats))
	for _, stat := range stats {
		items = append(items, alertingc.MetricSample{
			ID:         stat.ID,
			Name:       stat.Name,
			CPUPercent: stat.CPUPercent,
			MemPercent: stat.MemPercent,
		})
	}

	return items, nil
}

// HostInfo returns the host-level reading the host source alerts on.
func (a *AlertSource) HostInfo(ctx context.Context, envID string) (*alertingc.HostMetrics, error) {
	hostInfo, err := a.svc.HostInfo(ctx, envID)
	if err != nil {
		return nil, err
	}

	return &alertingc.HostMetrics{
		CPUPercent: hostInfo.Host.CPUPercent,
		MemPercent: hostInfo.Host.MemPercent,
		Load1:      hostInfo.Host.Load1,
		Load5:      hostInfo.Host.Load5,
		Load15:     hostInfo.Host.Load15,
		MemTotal:   hostInfo.Host.MemTotal,
		DiskTotal:  hostInfo.Disk.Total,
	}, nil
}

// HostFS returns the host filesystem reading; the error passes through untouched so the
// engine skips the tick instead of reading 0%.
func (a *AlertSource) HostFS(ctx context.Context, envID string) (alertingc.HostFSUsage, error) {
	u, err := a.fs.HostFS(ctx, envID)
	if err != nil {
		return alertingc.HostFSUsage{}, err
	}
	out := alertingc.HostFSUsage{Path: u.Path, Total: u.Total, Used: u.Used}
	for _, m := range u.Mounts {
		out.Mounts = append(out.Mounts, alertingc.HostFSMount{Path: m.Path, FSType: m.FSType, Total: m.Total, Used: m.Used})
	}
	return out, nil
}

// HostFSHealth maps the tracker state and reason; a host never seen has a zero LastSeen.
func (a *AlertSource) HostFSHealth(ctx context.Context, envID string) (alertingc.HostFSHealth, error) {
	st, err := a.fs.HostFSStatus(ctx, envID)
	if err != nil {
		return alertingc.HostFSHealth{}, err
	}
	out := alertingc.HostFSHealth{State: st.State, Reason: st.Reason}
	if st.LastSeen != nil {
		out.LastSeen = *st.LastSeen
	}
	return out, nil
}

// SubscribeEnvironmentInvalidation subscribes, on bus, what must be forgotten when an
// environment goes away: on environment.merged the merged-away environment's host disk
// tracking plus onMerge (the alert state cache, whose keys embed the environment id), and
// on environment.deleted its host disk tracking, which nothing else clears.
func SubscribeEnvironmentInvalidation(bus *hooks.Bus, onMerge ...func()) error {
	if _, err := hooks.Subscribe(bus, envc.MergedEvent, func(_ context.Context, m envc.Merged) {
		for _, fn := range onMerge {
			fn()
		}
		ForgetHostFS(m.SourceID)
	}); err != nil {
		return fmt.Errorf("subscribing to %s: %w", envc.MergedEvent.Name(), err)
	}
	if _, err := hooks.Subscribe(bus, envc.DeletedEvent, func(_ context.Context, d envc.Deleted) {
		ForgetHostFS(d.ID)
	}); err != nil {
		return fmt.Errorf("subscribing to %s: %w", envc.DeletedEvent.Name(), err)
	}
	return nil
}
