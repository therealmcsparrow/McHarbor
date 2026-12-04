// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import "github.com/therealmcsparrow/mcharbor/core/module"

// AppKey names the shared *AppDeps in a module plan. The composition root supplies it,
// and every module that registers routes requires it.
var AppKey = module.NewKey[*AppDeps]("app")
