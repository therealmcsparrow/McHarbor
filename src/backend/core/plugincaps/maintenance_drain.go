// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"slices"
	"strings"
)

// MaintenanceDrainRoutes fixes the routes a maintenance-drain names and the method of each:
// the host previews what would move with plan, moves it with drain and, when maintenance ends,
// undoes it with the optional restore.
var MaintenanceDrainRoutes = map[string]string{"plan": "GET", "drain": "POST", "restore": "POST"}

// maintenanceDrainRequired are the routes every maintenance-drain must name; restore is optional.
var maintenanceDrainRequired = []string{"plan", "drain"}

// validateMaintenanceDrain holds a drain to two of the plugin's own gated routes. The host
// calls them in-process as the operator who started maintenance, so a route with no key
// would let maintenance move guests its requester may not touch.
func validateMaintenanceDrain(doc *manifestDoc, c Capability) error {
	if err := token("subject_type", c.SubjectType); err != nil {
		return err
	}
	if !reI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if c.I18nNS != "" && !reNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, reNS)
	}
	keys := slices.Clone(maintenanceDrainRequired)
	required := make(map[string]string, len(c.Routes))
	for k, v := range c.Routes {
		if k != "restore" {
			required[k] = v
		}
	}
	if err := exactKeys("routes", required, keys); err != nil {
		return err
	}
	if _, ok := c.Routes["restore"]; ok {
		keys = append(keys, "restore")
	}
	for _, k := range keys {
		path := c.Routes[k]
		if strings.Contains(path, "{") {
			return fmt.Errorf("routes.%s: path %q must not carry placeholders; the host passes the environment as ?env=", k, path)
		}
		route, err := findRoute(doc, MaintenanceDrainRoutes[k], path, false)
		if err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
		if route.Public {
			return fmt.Errorf("routes.%s: %s %s is public; a drain route must carry the caller's identity", k, route.Method, path)
		}
		if route.Requires == "" {
			return fmt.Errorf("routes.%s: %s %s declares no requires_permission, so nothing gates the drain", k, route.Method, path)
		}
		if err := ownPermission(doc, route.Requires); err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
	}
	return nil
}

// MaintenanceDrains returns every loaded plugin's maintenance-drain declaration, one per subject type.
func (r *Registry) MaintenanceDrains() []Capability {
	return r.OfKind(KindMaintenanceDrain)
}
