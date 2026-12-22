// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import "sync"

var (
	heldMu   sync.RWMutex
	heldJobs = map[string]bool{}
)

// HoldWhileSealed declares, from the owning module's init, that the coordinated job named role reads or
// writes stored secrets. A sealed node then does not run it: no failure is recorded, and the first tick
// after the unseal picks the work up.
func HoldWhileSealed(role string) {
	heldMu.Lock()
	defer heldMu.Unlock()
	heldJobs[role] = true
}

// HeldJobs lists the declared jobs, so a node that is sealed can give up their locks to an unsealed one.
func HeldJobs() []string {
	heldMu.RLock()
	defer heldMu.RUnlock()
	out := make([]string, 0, len(heldJobs))
	for role := range heldJobs {
		out = append(out, role)
	}
	return out
}

// JobGate is the coordinator eligibility of a node: everything while gate is not sealed, and only jobs
// that need no secret while it is.
func JobGate(gate Gate) func(role string) bool {
	return func(role string) bool {
		if gate == nil || !gate.Sealed() {
			return true
		}
		heldMu.RLock()
		defer heldMu.RUnlock()
		return !heldJobs[role]
	}
}
