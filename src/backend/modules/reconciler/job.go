// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import "github.com/therealmcsparrow/mcharbor/core/module"

// DriftLoopJobKey carries the desired-state drift loop; the platform builds it, and this module starts it once every module
// has mounted and stops it before the pools it reads close.
var DriftLoopJobKey = module.NewKey[module.Job]("reconciler.drift_loop")

// init registers the job module, so deleting this package also stops the job from running.
func init() { module.Register(module.RunJob("reconciler.drift_loop", DriftLoopJobKey)) }
