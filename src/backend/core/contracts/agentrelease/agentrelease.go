// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package agentrelease is the contract the agent module serves stored agent releases
// through: the agentreleases store answers it, and the agent module never imports that module.
//
// Layer: platform.
package agentrelease

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Target is the slice of the agent release store the binary and image routes serve from.
type Target interface {
	TargetBinaryPath(ctx context.Context, osName, arch string) (path, version, build string)
	TargetImage(ctx context.Context, osName, arch string) (path, sha, ref, version string)
	TargetImageRef(ctx context.Context) string
}

// Key names the release target in a module plan; the agentreleases module provides it.
var Key = module.NewKey[Target]("agentrelease")
