// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"strings"
)

// HostnameProviderRoutes fixes the three routes a hostname-provider names and the method of
// each: the host asks for a public hostname with request, reads its provisioning state with
// status and gives it back with release.
var HostnameProviderRoutes = map[string]string{"request": "POST", "status": "GET", "release": "DELETE"}

// validateHostnameProvider holds a provider to three of the plugin's own gated routes. The host
// calls them in-process as the operator editing a page, so a route with no key would let a
// status page edit publish a hostname its editor may not manage, and a public one would carry
// no identity at all.
func validateHostnameProvider(doc *manifestDoc, c Capability) error {
	keys := []string{"request", "status", "release"}
	if err := exactKeys("routes", c.Routes, keys); err != nil {
		return err
	}
	for _, k := range keys {
		path := c.Routes[k]
		if strings.Contains(path, "{") {
			return fmt.Errorf("routes.%s: path %q must not carry placeholders; the host passes the environment as ?env= and the hostname in the body or ?hostname=", k, path)
		}
		route, err := findRoute(doc, HostnameProviderRoutes[k], path, false)
		if err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
		if route.Public {
			return fmt.Errorf("routes.%s: %s %s is public; a hostname route must carry the caller's identity", k, route.Method, path)
		}
		if route.Requires == "" {
			return fmt.Errorf("routes.%s: %s %s declares no requires_permission, so nothing gates the hostname", k, route.Method, path)
		}
		if err := ownPermission(doc, route.Requires); err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
	}
	return nil
}

// HostnameProviders returns every loaded plugin's hostname-provider declaration.
func (r *Registry) HostnameProviders() []Capability {
	return r.OfKind(KindHostnameProvider)
}
