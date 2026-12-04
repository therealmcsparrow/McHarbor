// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dockerinfo

import (
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; it needs nothing but the shared AppDeps, so Mount is its whole mount.
func init() { module.Register(module.Legacy("docker_info", router.AppKey, Mount)) }
