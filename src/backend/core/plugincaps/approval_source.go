// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"strings"
)

// ApprovalSourceRoutes fixes the two routes an approval-source names and the method of each: the
// host reads the plugin's proposed actions with pending and reports the verdict with decided.
var ApprovalSourceRoutes = map[string]string{"pending": "GET", "decided": "POST"}

// approvalSourcePermissions are the host keys each route must be gated on. The host calls them
// in-process as the person reading the queue or deciding, so the gate is the approvals key that
// person already holds rather than a key of the plugin's own.
var approvalSourcePermissions = map[string]string{"pending": "approvals.view", "decided": "approvals.decide"}

// validateApprovalSource holds a source to two of the plugin's own routes gated on the host's
// approvals keys, which the plugin must list under consumes_permissions. A route gated on anything
// else would let the queue reader or approver reach plugin state their role does not cover.
func validateApprovalSource(doc *manifestDoc, c Capability) error {
	if err := token("subject_type", c.SubjectType); err != nil {
		return err
	}
	keys := []string{"pending", "decided"}
	if err := exactKeys("routes", c.Routes, keys); err != nil {
		return err
	}
	for _, k := range keys {
		path := c.Routes[k]
		if strings.Contains(path, "{") {
			return fmt.Errorf("routes.%s: path %q must not carry placeholders", k, path)
		}
		route, err := findRoute(doc, ApprovalSourceRoutes[k], path, false)
		if err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
		if route.Public {
			return fmt.Errorf("routes.%s: %s %s is public; an approval route must carry the caller's identity", k, route.Method, path)
		}
		if route.Requires != approvalSourcePermissions[k] {
			return fmt.Errorf("routes.%s: %s %s must require %s, not %q", k, route.Method, path, approvalSourcePermissions[k], route.Requires)
		}
		if err := ownPermission(doc, route.Requires); err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
	}
	return nil
}

// ApprovalSources returns every loaded plugin's approval-source declaration, one per subject type.
func (r *Registry) ApprovalSources() []Capability {
	return r.OfKind(KindApprovalSource)
}
