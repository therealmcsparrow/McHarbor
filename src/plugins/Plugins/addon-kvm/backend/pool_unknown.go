// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"strings"
)

// agentPoolUnknown is the agent's errorCode for a guest message naming a pool id
// addon-compute never registered with it. An agent that predates the registry never
// sends it, and the stored-copy rule in resolvePool stays the only check there.
const agentPoolUnknown = "pool_unknown"

// poolUnknownRefusal turns the agent's pool_unknown refusal into the plugin's own
// pool_required validation error, so the operator sees the same message as for a
// pool that was never chosen; nil means raw is some other reply.
func poolUnknownRefusal(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	var reply struct {
		Error     string `json:"error"`
		ErrorCode string `json:"errorCode"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.ErrorCode != agentPoolUnknown {
		return nil
	}
	return invalid(codePoolRequired, "the host does not know this storage pool: "+strings.TrimSpace(reply.Error))
}
