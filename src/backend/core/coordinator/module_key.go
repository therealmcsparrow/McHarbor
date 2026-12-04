// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package coordinator

import "github.com/therealmcsparrow/mcharbor/core/module"

// Key names the process's coordinator in a module plan, for the modules that run a
// leader-only job through Run; a module that only asks LeaderOf uses contracts/coordinator.
var Key = module.NewKey[*Coordinator]("coordinator.instance")
