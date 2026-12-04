// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoheal

import "github.com/therealmcsparrow/mcharbor/core/module"

// EngineJobKey carries the auto-heal engine; the platform builds it, and this module starts it once every module
// has mounted and stops it before the pools it reads close.
var EngineJobKey = module.NewKey[module.Job]("autoheal.engine")

// init registers the job module, so deleting this package also stops the job from running.
func init() { module.Register(module.RunJob("autoheal.engine", EngineJobKey)) }
