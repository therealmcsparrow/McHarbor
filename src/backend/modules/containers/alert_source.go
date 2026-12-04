// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"database/sql"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// AlertSource answers the alert engine's container reads in the alerting contract's
// shapes, so the alerts module never imports this one or the Docker SDK.
type AlertSource struct {
	svc *Service
}

// NewAlertSource builds the alert engine's view of containers. It reads state only, so
// it needs no data directory and no secret resolver.
func NewAlertSource(dockerPool *docker.ClientPool, db *sql.DB) AlertSource {
	return AlertSource{svc: NewService(dockerPool, db, "", nil)}
}

// ListContainers lists the environment's containers.
func (a AlertSource) ListContainers(ctx context.Context, envID string, all bool) ([]alertingc.ContainerSummary, error) {
	items, err := a.svc.List(ctx, envID, all)
	if err != nil {
		return nil, err
	}

	results := make([]alertingc.ContainerSummary, 0, len(items))
	for _, item := range items {
		results = append(results, alertingc.ContainerSummary{
			ID:    item.ID,
			Names: item.Names,
			State: item.State,
		})
	}

	return results, nil
}

// InspectContainer returns the state, health and restart count alerts read.
func (a AlertSource) InspectContainer(ctx context.Context, envID, id string) (*alertingc.ContainerInspect, error) {
	info, err := a.svc.Inspect(ctx, envID, id)
	if err != nil {
		return nil, err
	}

	var state *alertingc.ContainerInspectState
	if info.State != nil {
		state = &alertingc.ContainerInspectState{
			FinishedAt: info.State.FinishedAt,
			StartedAt:  info.State.StartedAt,
			ExitCode:   info.State.ExitCode,
			OOMKilled:  info.State.OOMKilled,
		}
		// Health is nil for an image that declares no healthcheck,
		// which is most of them. The alerts module keeps its own
		// shape so it never imports the Docker SDK.
		if info.State.Health != nil {
			state.Health = &alertingc.ContainerHealth{Status: string(info.State.Health.Status)}
		}
	}

	return &alertingc.ContainerInspect{State: state, RestartCount: info.RestartCount}, nil
}

// CheckImageUpdates reports, per container, whether its image has a newer digest.
func (a AlertSource) CheckImageUpdates(ctx context.Context, envID string, containerIDs []string) ([]alertingc.ImageUpdateCheck, error) {
	items, err := a.svc.CheckImageUpdates(ctx, envID, containerIDs)
	if err != nil {
		return nil, err
	}

	results := make([]alertingc.ImageUpdateCheck, 0, len(items))
	for _, item := range items {
		results = append(results, alertingc.ImageUpdateCheck{
			ContainerID:     item.ContainerID,
			ContainerName:   item.ContainerName,
			CurrentDigest:   item.CurrentDigest,
			RemoteDigest:    item.RemoteDigest,
			UpdateAvailable: item.UpdateAvailable,
		})
	}

	return results, nil
}
