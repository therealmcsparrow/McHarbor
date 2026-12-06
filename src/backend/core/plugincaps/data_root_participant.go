// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The two modes a data-root participant runs in. In lifecycle mode the host's move engine
// stops, repoints and restarts the plugin's workloads and copies their files itself; in
// delegate mode the plugin moves its own data and the host only starts it and reads its status.
const (
	DataRootModeLifecycle = "lifecycle"
	DataRootModeDelegate  = "delegate"
)

// DataRootMovePermission is the host key a participant must consume: the host calls the
// participant's routes in-process as the operator who started the move, who holds it.
const DataRootMovePermission = "data_root.move"

// DataRootLifecycleRoutes fixes the routes a lifecycle participant names and the method of each.
var DataRootLifecycleRoutes = map[string]string{"list": "GET", "stop": "POST", "repoint": "POST", "start": "POST", "health": "GET"}

// DataRootDelegateRoutes fixes the routes a delegate participant names and the method of each.
var DataRootDelegateRoutes = map[string]string{"apply": "POST", "status": "GET"}

// dataRootRouteOrder checks each mode's routes in a fixed order, so a manifest with several
// faults is always refused with the same message on the host and in the CLI.
var dataRootRouteOrder = map[string][]string{
	DataRootModeLifecycle: {"list", "stop", "repoint", "start", "health"},
	DataRootModeDelegate:  {"apply", "status"},
}

// validateDataRootParticipant holds a participant to its mode's routes, each one the plugin
// declares, non-public and gated by a key the plugin adds. The host calls them as the move's
// requester, so an ungated or borrowed gate would let a move reach workloads that person may not.
func validateDataRootParticipant(doc *manifestDoc, c Capability) error {
	order, ok := dataRootRouteOrder[c.Mode]
	if !ok {
		return fmt.Errorf("mode %q must be lifecycle or delegate", c.Mode)
	}
	if !reI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if !reNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, reNS)
	}
	if !slices.Contains(doc.ConsumesPermissions, DataRootMovePermission) {
		return errors.New("consumes_permissions must include data_root.move; the host calls the participant as the move's requester")
	}
	methods := DataRootLifecycleRoutes
	if c.Mode == DataRootModeDelegate {
		methods = DataRootDelegateRoutes
	}
	if err := exactKeys("routes", c.Routes, order); err != nil {
		return err
	}
	for _, k := range order {
		path := c.Routes[k]
		if strings.Contains(path, "{") {
			return fmt.Errorf("routes.%s: path %q must not carry placeholders; the host passes the environment as ?env=", k, path)
		}
		route, err := findRoute(doc, methods[k], path, false)
		if err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
		if route.Public {
			return fmt.Errorf("routes.%s: %s %s is public; a data-root route must carry the caller's identity", k, route.Method, path)
		}
		if route.Requires == "" {
			return fmt.Errorf("routes.%s: %s %s declares no requires_permission, so nothing gates the participant", k, route.Method, path)
		}
		if err := addedPermission(doc, route.Requires); err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
	}
	return nil
}

// DataRootParticipants returns every loaded plugin's data-root participant, at most one per
// plugin; an empty result means a move plans and runs without plugin workloads.
func (r *Registry) DataRootParticipants() []Capability {
	return r.OfKind(KindDataRootParticipant)
}
