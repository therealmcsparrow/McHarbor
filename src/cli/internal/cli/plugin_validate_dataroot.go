// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// pluginDataRootMovePermission mirrors the host's plugincaps.DataRootMovePermission.
const pluginDataRootMovePermission = "data_root.move"

// pluginDataRootRoutes mirrors the host's plugincaps.DataRootLifecycleRoutes and
// DataRootDelegateRoutes, keyed by mode.
var pluginDataRootRoutes = map[string]map[string]string{
	"lifecycle": {"list": "GET", "stop": "POST", "repoint": "POST", "start": "POST", "health": "GET"},
	"delegate":  {"apply": "POST", "status": "GET"},
}

// pluginDataRootRouteOrder mirrors the host's dataRootRouteOrder, so a manifest with several
// faults is refused with the same first message on both sides.
var pluginDataRootRouteOrder = map[string][]string{
	"lifecycle": {"list", "stop", "repoint", "start", "health"},
	"delegate":  {"apply", "status"},
}

// validateCapDataRoot mirrors the host's plugincaps.validateDataRootParticipant.
func validateCapDataRoot(m pluginManifest, c pluginCapDecl) error {
	order, ok := pluginDataRootRouteOrder[c.Mode]
	if !ok {
		return fmt.Errorf("mode %q must be lifecycle or delegate", c.Mode)
	}
	if !rePluginRunbookI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if !rePluginRunbookNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, rePluginRunbookNS)
	}
	if !slices.Contains(m.ConsumesPerms, pluginDataRootMovePermission) {
		return errors.New("consumes_permissions must include data_root.move; the host calls the participant as the move's requester")
	}
	if err := capExactKeys("routes", c.Routes, order); err != nil {
		return err
	}
	methods := pluginDataRootRoutes[c.Mode]
	for _, k := range order {
		path := c.Routes[k]
		if strings.Contains(path, "{") {
			return fmt.Errorf("routes.%s: path %q must not carry placeholders; the host passes the environment as ?env=", k, path)
		}
		route, err := capFindRoute(m, methods[k], path, false)
		if err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
		if route.Public {
			return fmt.Errorf("routes.%s: %s %s is public; a data-root route must carry the caller's identity", k, route.Method, path)
		}
		if route.Requires == "" {
			return fmt.Errorf("routes.%s: %s %s declares no requires_permission, so nothing gates the participant", k, route.Method, path)
		}
		if err := capAddedPermission(m, route.Requires); err != nil {
			return fmt.Errorf("routes.%s: %w", k, err)
		}
	}
	return nil
}

// capAddedPermission mirrors the host's plugincaps.addedPermission: the key must be one the
// plugin adds, never one it only consumes.
func capAddedPermission(m pluginManifest, key string) error {
	if !rePermissionKey.MatchString(key) {
		return fmt.Errorf("permission %q is not a permission key", key)
	}
	for _, p := range m.AddsPerms {
		if p.Key == key {
			return nil
		}
	}
	return fmt.Errorf("permission %q is not in adds_permissions", key)
}
