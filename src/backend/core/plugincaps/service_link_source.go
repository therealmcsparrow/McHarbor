// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"net/http"
	"strings"
)

// validateServiceLinkSource holds a service-link-source to one GET list route the plugin gates with
// a key it owns or consumes, plus a group label. The host reads the route as the signed-in
// operator and merges its rows into the launcher surfaces, so an ungated route would publish
// every row to anyone who can open McHarbor.
func validateServiceLinkSource(doc *manifestDoc, c Capability) error {
	if strings.Contains(c.Path, "{") {
		return fmt.Errorf("path %q must not carry placeholders; the host calls it with ?env= only", c.Path)
	}
	route, err := findRoute(doc, http.MethodGet, c.Path, false)
	if err != nil {
		return err
	}
	if route.Public || route.Requires == "" {
		return fmt.Errorf("GET %s declares no requires_permission, so nothing gates the links", c.Path)
	}
	if err := ownPermission(doc, route.Requires); err != nil {
		return err
	}
	return backupLabel(c)
}

// ServiceLinkSources returns every loaded plugin's service-link-source declaration.
func (r *Registry) ServiceLinkSources() []Capability {
	return r.OfKind(KindServiceLinkSource)
}
