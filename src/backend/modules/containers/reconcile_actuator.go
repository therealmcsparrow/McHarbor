// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"fmt"
	"log/slog"

	cerrdefs "github.com/containerd/errdefs"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
)

// ReconcileActuator is the reconciler's container half over Service, so a reconciler
// action takes exactly the path a person's click would, protected containers included.
type ReconcileActuator struct {
	Containers *Service
}

// NewReconcileActuator returns svc as the reconciler's container actions.
func NewReconcileActuator(svc *Service) ReconcileActuator { return ReconcileActuator{Containers: svc} }

// Start starts a container by name.
func (a ReconcileActuator) Start(ctx context.Context, envID, name string) error {
	return a.Containers.Start(ctx, envID, name)
}

// Stop stops a container by name with Docker's default grace period.
func (a ReconcileActuator) Stop(ctx context.Context, envID, name string) error {
	return a.Containers.Stop(ctx, envID, name, 10)
}

// Remove force-removes a container and keeps its anonymous volumes, which
// are data a desired state never declared and so never gets to delete.
func (a ReconcileActuator) Remove(ctx context.Context, envID, name string) error {
	return a.Containers.Remove(ctx, envID, name, true, false)
}

// Recreate recreates a container with the plan's overrides. On one of McHarbor's own
// containers it needs an operator holding host_self.manage; an enforcement pass has none.
func (a ReconcileActuator) Recreate(ctx context.Context, envID, name string, req docker.RecreateRequest) error {
	if err := a.guardSelfContainer(ctx, envID, name); err != nil {
		return err
	}
	_, err := a.Containers.Recreate(ctx, envID, name, req)
	return err
}

// guardSelfContainer refuses acting on a McHarbor or operator-protected container unless
// ctx carries an operator's host_self.manage decision. The enforcement loop runs with no
// user, which selfguard.Allowed would read as McHarbor acting for itself.
func (a ReconcileActuator) guardSelfContainer(ctx context.Context, envID, name string) error {
	info, err := a.Containers.Inspect(ctx, envID, name)
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("inspecting %s before a self-protection check: %w", name, err)
	}
	kind := docker.ClassifyContainer(info)
	if kind == docker.SelfTargetNone {
		return nil
	}
	if err := selfguard.RequireAttended(ctx, i18n.ErrHostSelfContainerRequired, string(kind), nil); err != nil {
		slog.Warn("reconciler: refused to act on a McHarbor container", "env", envID, "container", name, "error", err)
		return err
	}
	return nil
}
