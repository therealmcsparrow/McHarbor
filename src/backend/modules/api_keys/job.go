// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import "github.com/therealmcsparrow/mcharbor/core/module"

// UsageRecorderJobKey carries the API key usage recorder, whose Stop drains the last requests; the platform builds it, and this module starts it once every module
// has mounted and stops it before the pools it reads close.
var UsageRecorderJobKey = module.NewKey[module.Job]("api_keys.usage_recorder")

// init registers the job module, so deleting this package also stops the job from running.
func init() { module.Register(module.RunJob("api_keys.usage_recorder", UsageRecorderJobKey)) }
