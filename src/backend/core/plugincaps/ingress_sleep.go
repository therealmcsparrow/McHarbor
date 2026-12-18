// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"strings"
)

// IngressSleepRoutes fixes the one route an ingress-sleep declares and its method: sleep parks the
// routes that front a compose project behind the host's wake handler, or gives them back.
var IngressSleepRoutes = map[string]string{"sleep": "POST"}

// validateIngressSleep holds the capability to one of the plugin's own gated routes. The host calls
// it in-process as the operator who set the stack's sleep policy, so a route with no key would let
// anyone point a public hostname at the wake handler, and a public one would carry no identity.
func validateIngressSleep(doc *manifestDoc, c Capability) error {
	if err := exactKeys("routes", c.Routes, []string{"sleep"}); err != nil {
		return err
	}
	path := c.Routes["sleep"]
	if strings.Contains(path, "{") {
		return fmt.Errorf("routes.sleep: path %q must not carry placeholders; the host passes the environment as ?env= and the rest in the body", path)
	}
	route, err := findRoute(doc, IngressSleepRoutes["sleep"], path, false)
	if err != nil {
		return fmt.Errorf("routes.sleep: %w", err)
	}
	if route.Public {
		return fmt.Errorf("routes.sleep: %s %s is public; an ingress route must carry the caller's identity", route.Method, path)
	}
	if route.Requires == "" {
		return fmt.Errorf("routes.sleep: %s %s declares no requires_permission, so nothing gates the proxy", route.Method, path)
	}
	if err := ownPermission(doc, route.Requires); err != nil {
		return fmt.Errorf("routes.sleep: %w", err)
	}
	return nil
}

// IngressSleep returns every loaded plugin's ingress-sleep declaration.
func (r *Registry) IngressSleep() []Capability {
	return r.OfKind(KindIngressSleep)
}
