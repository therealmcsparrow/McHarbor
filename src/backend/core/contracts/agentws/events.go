// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agentws

import "github.com/therealmcsparrow/mcharbor/core/hooks"

// Connected describes an agent that just registered; DataRootHello is the opaque handshake
// body the data-root module decodes, so this contract names no feature.
type Connected struct {
	EnvID         string
	Version       string
	Build         string
	InstallKind   string
	Capabilities  []string
	DataRootHello []byte
}

// ConnectedEvent is the agent.connected domain event, published right after the pool
// registers the connection; it is not offered to plugins.
var ConnectedEvent = hooks.NewEvent[Connected]("agent.connected")
