// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agentreleases

import (
	agentreleasec "github.com/therealmcsparrow/mcharbor/core/contracts/agentrelease"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Wire creates the shared store before the agent module mounts, because its binary
// route serves the target from the first request, and hands set (the agent module's
// SetReleaseSource) the lookup of whichever store is current.
func Wire(app *router.AppDeps, set func(func() agentreleasec.Target)) {
	Shared(app)
	set(CurrentTarget)
}

// CurrentTarget returns the current store as the release Target, or a nil interface
// (never a typed nil) when there is none.
func CurrentTarget() agentreleasec.Target {
	if s := Current(); s != nil {
		return s
	}
	return nil
}
