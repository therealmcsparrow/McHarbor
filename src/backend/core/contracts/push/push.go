// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package push is the contract a module uses to raise an on-call Web Push
// notification without importing the push module.
//
// Layer: platform.
package push

import (
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/pushmsg"
)

// Notifier sends one notification to everyone in the audience. A nil Notifier
// means push is not wired, and the caller sends nothing.
type Notifier interface {
	Notify(n pushmsg.Notification, aud pushmsg.Audience)
}

// Key names the push service in a module plan; main.go supplies it.
var Key = module.NewKey[Notifier]("push")
