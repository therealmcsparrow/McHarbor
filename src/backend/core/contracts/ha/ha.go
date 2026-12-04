// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package ha is the contract for the HA controller's mode, which compliance
// reports on without importing the cluster module.
//
// Layer: platform.
package ha

import "github.com/therealmcsparrow/mcharbor/core/module"

// Mode exposes the current HA mode ("peer", "active-active", "active-passive").
// A nil Mode means no controller, which reporting reads as an unknown mode.
type Mode interface {
	Mode() string
}

// Key names the HA controller in a module plan; main.go supplies it.
var Key = module.NewKey[Mode]("ha")
