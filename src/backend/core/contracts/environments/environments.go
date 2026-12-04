// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package environments is the contract for ephemeral preview environments,
// which GitOps creates and reaps without importing the environments module.
//
// Layer: platform.
package environments

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// EphemeralProvisioner creates, inspects and destroys the short-lived
// environments a preview deploys into.
type EphemeralProvisioner interface {
	CreateEphemeralEnvironment(ctx context.Context, actorUserID, name, previewID, expiresAt string) (string, error)
	DestroyEphemeralEnvironment(ctx context.Context, envID, previewID string) error
	EphemeralPreviewOf(ctx context.Context, envID string) (previewID string, ephemeral bool, err error)
	ReapExpiredEphemeral(ctx context.Context) (int, error)
}

// Key names the environments service in a module plan; the environments module provides it.
var Key = module.NewKey[EphemeralProvisioner]("environments")
