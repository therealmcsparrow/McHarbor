// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"strings"
)

// SecretSourceRoutes fixes the two routes a secret-source names and the method of each: get fetches
// one value from the external manager and test proves a source's address and login work.
var SecretSourceRoutes = map[string]string{"get": "POST", "test": "POST"}

// secretSourcePermission is the host key both routes must be gated on. The host calls them in-process
// while resolving a reference, as the person deploying, so the gate is the vault's own use key.
const secretSourcePermission = "secrets.use"

// validateSecretSource holds a source to a provider type token, a label in the plugin's namespace and
// two of its own POST routes gated on secrets.use, which the plugin must list under consumes_permissions.
// Placeholders are refused because the host names no id in the path; the body carries everything.
func validateSecretSource(doc *manifestDoc, c Capability) error {
	if err := token("provider_type", c.ProviderType); err != nil {
		return err
	}
	if err := token("i18n_ns", c.I18nNS); err != nil {
		return err
	}
	keys := []string{"get", "test"}
	if err := exactKeys("routes", c.Routes, keys); err != nil {
		return err
	}
	for _, k := range keys {
		path := c.Routes[k]
		if strings.Contains(path, "{") {
			return fmt.Errorf("routes.%s: path %q must not carry placeholders", k, path)
		}
		route, err := findRoute(doc, SecretSourceRoutes[k], path, false)
		if err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
		if route.Public {
			return fmt.Errorf("routes.%s: %s %s is public; a secret-source route must carry the caller's identity", k, route.Method, path)
		}
		if route.Requires != secretSourcePermission {
			return fmt.Errorf("routes.%s: %s %s must require %s, not %q", k, route.Method, path, secretSourcePermission, route.Requires)
		}
		if err := ownPermission(doc, route.Requires); err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
	}
	return nil
}

// SecretSources returns every loaded plugin's secret-source declaration, one per provider type.
func (r *Registry) SecretSources() []Capability {
	return r.OfKind(KindSecretSource)
}

// SecretSource returns the declaration serving providerType, so a stored source finds the plugin
// that fetches for it without the host knowing which plugin that is.
func (r *Registry) SecretSource(providerType string) (Capability, bool) {
	return r.Provider(KindSecretSource, providerType)
}
