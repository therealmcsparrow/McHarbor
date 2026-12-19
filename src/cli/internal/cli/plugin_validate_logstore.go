// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// pluginLogStoreFilter mirrors the host's plugincaps.LogStoreFilter.
type pluginLogStoreFilter struct {
	Key      string `yaml:"key"`
	LabelKey string `yaml:"label_key"`
}

// pluginLogsViewPermission mirrors the host's plugincaps.LogsViewPermission.
const pluginLogsViewPermission = "logs.view"

// pluginLogStoreFilterKeys mirrors the host's plugincaps.LogStoreFilterKeys.
var pluginLogStoreFilterKeys = []string{"stack", "service", "container", "namespace", "pod"}

// pluginLogStoreRoutes mirrors the host's plugincaps.LogStoreRoutes.
var pluginLogStoreRoutes = map[string]string{"query": "POST", "labels": "GET", "manifest": "GET"}

var pluginLogStoreRouteOrder = []string{"query", "labels", "manifest"}

// pluginKubernetesApplyRoutes mirrors the host's plugincaps.KubernetesApplyRoutes.
var pluginKubernetesApplyRoutes = map[string]string{"apply": "POST", "targets": "GET"}

var pluginKubernetesApplyRouteOrder = []string{"apply", "targets"}

// validateCapLogStore mirrors the host's plugincaps.validateLogStore.
func validateCapLogStore(m pluginManifest, c pluginCapDecl) error {
	if !rePluginRunbookI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if !rePluginRunbookNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, rePluginRunbookNS)
	}
	if !slices.Contains(m.ConsumesPerms, pluginLogsViewPermission) {
		return errors.New("consumes_permissions must include logs.view; the host serves stored logs behind it")
	}
	if err := capOptionalKeys("routes", c.Routes, pluginLogStoreRouteOrder, []string{"query", "labels"}); err != nil {
		return err
	}
	for _, k := range pluginLogStoreRouteOrder {
		if _, ok := c.Routes[k]; !ok {
			continue
		}
		if err := capGatedRoute(m, k, pluginLogStoreRoutes[k], c.Routes[k], "a log-store route", "the stored logs"); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for i, f := range c.Filters {
		if !slices.Contains(pluginLogStoreFilterKeys, f.Key) {
			return fmt.Errorf("filters[%d].key %q must be one of %v", i, f.Key, pluginLogStoreFilterKeys)
		}
		if seen[f.Key] {
			return fmt.Errorf("filters[%d].key %q is declared twice", i, f.Key)
		}
		seen[f.Key] = true
		if !rePluginRunbookI18nKey.MatchString(f.LabelKey) {
			return fmt.Errorf("filters[%d].label_key %q is not an i18n key", i, f.LabelKey)
		}
	}
	return nil
}

// validateCapKubernetesApply mirrors the host's plugincaps.validateKubernetesApply.
func validateCapKubernetesApply(m pluginManifest, c pluginCapDecl) error {
	if err := capExactKeys("routes", c.Routes, pluginKubernetesApplyRouteOrder); err != nil {
		return err
	}
	for _, k := range pluginKubernetesApplyRouteOrder {
		if err := capGatedRoute(m, k, pluginKubernetesApplyRoutes[k], c.Routes[k], "an apply route", "the apply"); err != nil {
			return err
		}
	}
	return nil
}

// capOptionalKeys mirrors the host's plugincaps.optionalKeys.
func capOptionalKeys(field string, m map[string]string, known, required []string) error {
	for k := range m {
		if !slices.Contains(known, k) {
			return fmt.Errorf("%s.%s is not a known key (known: %v)", field, k, known)
		}
	}
	for _, k := range known {
		v, ok := m[k]
		if (ok || slices.Contains(required, k)) && strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s.%s is required", field, k)
		}
	}
	return nil
}

// capGatedRoute mirrors the host's plugincaps.gatedRoute.
func capGatedRoute(m pluginManifest, key, method, path, what, gates string) error {
	if strings.Contains(path, "{") {
		return fmt.Errorf("routes.%s: path %q must not carry placeholders; the host passes the environment as ?env=", key, path)
	}
	route, err := capFindRoute(m, method, path, false)
	if err != nil {
		return fmt.Errorf("routes.%s: %w", key, err)
	}
	if route.Public {
		return fmt.Errorf("routes.%s: %s %s is public; %s must carry the caller's identity", key, route.Method, path, what)
	}
	if route.Requires == "" {
		return fmt.Errorf("routes.%s: %s %s declares no requires_permission, so nothing gates %s", key, route.Method, path, gates)
	}
	if err := capAddedPermission(m, route.Requires); err != nil {
		return fmt.Errorf("routes.%s: %w", key, err)
	}
	return nil
}
