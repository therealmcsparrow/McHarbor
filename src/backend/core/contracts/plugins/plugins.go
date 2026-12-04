// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package plugins types the host's handle on the plugin runtime, so AppDeps
// holds a contract rather than `any` while core/router stays below core/pluginruntime.
//
// Layer: platform.
package plugins

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Runtime is what every holder of the plugin runtime may rely on. Consumers
// still assert their own narrower adapter interfaces on it; nil means no runtime booted.
type Runtime interface {
	LoadCounts() (loaded, failed int)
	Rescan(ctx context.Context) error
}

// Key names the plugin runtime in a module plan; main.go supplies it after boot.
var Key = module.NewKey[Runtime]("plugins.runtime")
