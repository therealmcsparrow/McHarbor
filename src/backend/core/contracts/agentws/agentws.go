// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package agentws names the agent WebSocket endpoint as a contract, so demo
// mode can serve its fake agents through the real handler without importing it.
//
// Layer: platform.
package agentws

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Key names the agent WebSocket handler in a module plan; the agent module provides it.
var Key = module.NewKey[http.Handler]("agent.ws")
