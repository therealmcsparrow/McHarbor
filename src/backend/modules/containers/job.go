// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import "github.com/therealmcsparrow/mcharbor/core/module"

// HealthCollectorJobKey carries the container health and uptime collector; the platform builds it, and this module starts it once every module
// has mounted and stops it before the pools it reads close.
var HealthCollectorJobKey = module.NewKey[module.Job]("containers.health_collector")

// init registers the job module, so deleting this package also stops the job from running.
func init() { module.Register(module.RunJob("containers.health_collector", HealthCollectorJobKey)) }
