// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import "github.com/therealmcsparrow/mcharbor/core/module"

// HealthCollectorJobKey carries the agent connection health collector; the platform builds it, and this module starts it once every module
// has mounted and stops it before the pools it reads close.
var HealthCollectorJobKey = module.NewKey[module.Job]("agent.health_collector")

// init registers the job module, so deleting this package also stops the job from running.
func init() { module.Register(module.RunJob("agent.health_collector", HealthCollectorJobKey)) }
