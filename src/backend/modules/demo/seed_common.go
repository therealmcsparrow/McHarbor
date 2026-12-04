// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package demo

import "errors"

// errNotDemo refuses a seed on a process that is not in demo mode, because the only
// database it could then be writing is the real one.
var errNotDemo = errors.New("demo: refusing to seed Git and GitOps data outside demo mode")

// gitSeedCounts is what the Git and GitOps seed wrote, for the boot log.
type gitSeedCounts struct {
	Repos, Deployments, Pipelines, Stages, Promotions, Approvals, Previews, Stacks int
}

func containsKey(keys []string, key string) bool {
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}
