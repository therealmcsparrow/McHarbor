// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package coordinator is the contract every periodic singleton uses to ask
// whether this node holds its lease, so a three-node cluster runs each job once.
//
// Layer: platform.
package coordinator

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Leader is the part of the advisory-lock coordinator a scheduled job needs.
// A nil Leader means every node treats itself as the leader, the single-node behaviour.
type Leader interface {
	LeaderOf(ctx context.Context, name string) bool
	NodeID() string
}

// Key names the coordinator in a module plan; main.go supplies it.
var Key = module.NewKey[Leader]("coordinator")
