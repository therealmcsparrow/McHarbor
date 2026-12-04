// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dockerinfo

import (
	"context"

	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// AlertSource answers the disk alerts' Docker storage metadata read.
type AlertSource struct {
	svc *Service
}

// NewAlertSource builds the alert engine's view of the daemon's system info.
func NewAlertSource(dockerPool *docker.ClientPool) AlertSource {
	return AlertSource{svc: NewService(dockerPool)}
}

// SystemInfo returns the storage driver status.
func (a AlertSource) SystemInfo(ctx context.Context, envID string) (*alertingc.SystemInfo, error) {
	info, err := a.svc.SystemInfo(ctx, envID)
	if err != nil {
		return nil, err
	}

	return &alertingc.SystemInfo{DriverStatus: info.DriverStatus}, nil
}
