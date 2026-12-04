// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package activity

import "github.com/therealmcsparrow/mcharbor/core/module"

// CollectorJobKey carries the Docker event activity collector; the platform builds it, and this module starts it once every module
// has mounted and stops it before the pools it reads close.
var CollectorJobKey = module.NewKey[module.Job]("activity.collector")

// init registers the job module, so deleting this package also stops the job from running.
func init() { module.Register(module.RunJob("activity.collector", CollectorJobKey)) }
