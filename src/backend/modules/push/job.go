// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package push

import "github.com/therealmcsparrow/mcharbor/core/module"

// DeliveryJobKey carries the web push delivery worker; the platform builds it, and this module starts it once every module
// has mounted and stops it before the pools it reads close.
var DeliveryJobKey = module.NewKey[module.Job]("push.delivery")

// init registers the job module, so deleting this package also stops the job from running.
func init() { module.Register(module.RunJob("push.delivery", DeliveryJobKey)) }
