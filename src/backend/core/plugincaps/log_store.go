// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// LogStoreFilter is one label a log store can filter stored lines on, with the label the
// host's filter bar shows for it, resolved in the capability's own namespace.
type LogStoreFilter struct {
	Key      string `yaml:"key" json:"key"`
	LabelKey string `yaml:"label_key" json:"labelKey"`
}

// LogsViewPermission is the host key a log store must consume: the host serves stored logs
// behind it and calls the store's routes in-process as the requester who holds it.
const LogsViewPermission = "logs.view"

// LogStoreFilterKeys is the closed set of labels the host's stored-logs view knows how to
// offer: Compose stacks and services, containers, and Kubernetes namespaces and pods.
var LogStoreFilterKeys = []string{"stack", "service", "container", "namespace", "pod"}

// LogStoreRoutes fixes the routes a log store names and the method of each. manifest is
// optional: a store that can ship pod logs hands the host a Kubernetes manifest to apply.
var LogStoreRoutes = map[string]string{"query": "POST", "labels": "GET", "manifest": "GET"}

// logStoreRouteOrder checks the routes in a fixed order, so a manifest with several faults is
// always refused with the same message on the host and in the CLI.
var logStoreRouteOrder = []string{"query", "labels", "manifest"}

// KubernetesApplyRoutes fixes the two routes a Kubernetes applier names: apply takes a
// manifest for one cluster, targets lists the clusters the requester may choose.
var KubernetesApplyRoutes = map[string]string{"apply": "POST", "targets": "GET"}

var kubernetesApplyRouteOrder = []string{"apply", "targets"}

// validateLogStore holds a log store to its gated routes and to filters the host offers. The
// host calls the routes as the requester, so an ungated or borrowed gate would let a reader of
// live logs read stored ones the plugin meant to keep behind its own key.
func validateLogStore(doc *manifestDoc, c Capability) error {
	if !reI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if !reNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, reNS)
	}
	if !slices.Contains(doc.ConsumesPermissions, LogsViewPermission) {
		return errors.New("consumes_permissions must include logs.view; the host serves stored logs behind it")
	}
	if err := optionalKeys("routes", c.Routes, logStoreRouteOrder, []string{"query", "labels"}); err != nil {
		return err
	}
	for _, k := range logStoreRouteOrder {
		if _, ok := c.Routes[k]; !ok {
			continue
		}
		if err := gatedRoute(doc, k, LogStoreRoutes[k], c.Routes[k], "a log-store route", "the stored logs"); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for i, f := range c.Filters {
		if !slices.Contains(LogStoreFilterKeys, f.Key) {
			return fmt.Errorf("filters[%d].key %q must be one of %v", i, f.Key, LogStoreFilterKeys)
		}
		if seen[f.Key] {
			return fmt.Errorf("filters[%d].key %q is declared twice", i, f.Key)
		}
		seen[f.Key] = true
		if !reI18nKey.MatchString(f.LabelKey) {
			return fmt.Errorf("filters[%d].label_key %q is not an i18n key", i, f.LabelKey)
		}
	}
	return nil
}

// validateKubernetesApply holds an applier to two of the plugin's own gated routes. The host
// hands it a manifest another plugin generated, as the requester, so the applier's own key is
// the one that decides whether that person may change the cluster.
func validateKubernetesApply(doc *manifestDoc, c Capability) error {
	if err := exactKeys("routes", c.Routes, kubernetesApplyRouteOrder); err != nil {
		return err
	}
	for _, k := range kubernetesApplyRouteOrder {
		if err := gatedRoute(doc, k, KubernetesApplyRoutes[k], c.Routes[k], "an apply route", "the apply"); err != nil {
			return err
		}
	}
	return nil
}

// optionalKeys is exactKeys for a map where only required must be present.
func optionalKeys(field string, m map[string]string, known, required []string) error {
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

// gatedRoute requires a capability route to be a declared, placeholder-free, non-public route
// gated by a key the plugin adds, because the host calls it in-process as the requester.
func gatedRoute(doc *manifestDoc, key, method, path, what, gates string) error {
	if strings.Contains(path, "{") {
		return fmt.Errorf("routes.%s: path %q must not carry placeholders; the host passes the environment as ?env=", key, path)
	}
	route, err := findRoute(doc, method, path, false)
	if err != nil {
		return fmt.Errorf("routes.%s: %w", key, err)
	}
	if route.Public {
		return fmt.Errorf("routes.%s: %s %s is public; %s must carry the caller's identity", key, route.Method, path, what)
	}
	if route.Requires == "" {
		return fmt.Errorf("routes.%s: %s %s declares no requires_permission, so nothing gates %s", key, route.Method, path, gates)
	}
	if err := addedPermission(doc, route.Requires); err != nil {
		return fmt.Errorf("routes.%s: %w", key, err)
	}
	return nil
}

// resolveRoutePermissions copies each named route's requires_permission onto a validated
// log-store, kubernetes-apply or stack-import, so the host gates on the key the plugin itself enforces.
func resolveRoutePermissions(doc *manifestDoc, c *Capability) {
	methods := map[Kind]map[string]string{KindLogStore: LogStoreRoutes, KindKubernetesApply: KubernetesApplyRoutes, KindStackImport: StackImportRoutes}[c.Kind]
	if methods == nil {
		return
	}
	c.RoutePermissions = map[string]string{}
	for key, path := range c.Routes {
		if route, err := findRoute(doc, methods[key], path, false); err == nil {
			c.RoutePermissions[key] = route.Requires
		}
	}
}

// LogStore returns the loaded log store, the first in slug order when two plugins declare one,
// and false when none is loaded: the host then offers live logs only.
func (r *Registry) LogStore() (Capability, bool) {
	stores := r.OfKind(KindLogStore)
	if len(stores) == 0 {
		return Capability{}, false
	}
	return stores[0], true
}

// KubernetesApplier returns the loaded Kubernetes applier, first in slug order, and false when
// none is loaded: a log store's pod-log manifest is then only offered for download.
func (r *Registry) KubernetesApplier() (Capability, bool) {
	appliers := r.OfKind(KindKubernetesApply)
	if len(appliers) == 0 {
		return Capability{}, false
	}
	return appliers[0], true
}
