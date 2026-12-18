// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"strings"
)

// IngressMetricsRoutes fixes the two routes an ingress-metrics declares and the method of each:
// metrics reads the request counters of the proxy's hosts, upstream asks the plugin to put the
// replicas of one compose service behind a single name the proxy load-balances over.
var IngressMetricsRoutes = map[string]string{"metrics": "GET", "upstream": "POST"}

// validateIngressMetrics holds the capability to two of the plugin's own gated routes. The host
// calls them in-process as an operator, so a route with no key would hand request counts and the
// power to rewrite a proxy upstream to anyone, and a public one would carry no identity at all.
func validateIngressMetrics(doc *manifestDoc, c Capability) error {
	keys := []string{"metrics", "upstream"}
	if err := exactKeys("routes", c.Routes, keys); err != nil {
		return err
	}
	for _, k := range keys {
		path := c.Routes[k]
		if strings.Contains(path, "{") {
			return fmt.Errorf("routes.%s: path %q must not carry placeholders; the host passes the environment as ?env= and the rest in the body or query", k, path)
		}
		route, err := findRoute(doc, IngressMetricsRoutes[k], path, false)
		if err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
		if route.Public {
			return fmt.Errorf("routes.%s: %s %s is public; an ingress route must carry the caller's identity", k, route.Method, path)
		}
		if route.Requires == "" {
			return fmt.Errorf("routes.%s: %s %s declares no requires_permission, so nothing gates the proxy", k, route.Method, path)
		}
		if err := ownPermission(doc, route.Requires); err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
	}
	return nil
}

// IngressMetrics returns every loaded plugin's ingress-metrics declaration.
func (r *Registry) IngressMetrics() []Capability {
	return r.OfKind(KindIngressMetrics)
}
