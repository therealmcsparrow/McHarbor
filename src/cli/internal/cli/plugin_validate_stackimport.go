// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"fmt"
	"slices"
)

// pluginStackImportSubjects mirrors the host's plugincaps.StackImportSubjects.
var pluginStackImportSubjects = []string{"swarm", "kubernetes"}

// pluginStackImportRoutes mirrors the host's plugincaps.StackImportRoutes.
var pluginStackImportRoutes = map[string]string{"import": "POST", "targets": "GET"}

var pluginStackImportRouteOrder = []string{"import", "targets"}

// pluginStackImportNeedsTarget mirrors the host's plugincaps.stackImportNeedsTarget.
var pluginStackImportNeedsTarget = map[string]bool{"kubernetes": true}

// validateCapStackImport mirrors the host's plugincaps.validateStackImport.
func validateCapStackImport(m pluginManifest, c pluginCapDecl) error {
	if !slices.Contains(pluginStackImportSubjects, c.SubjectType) {
		return fmt.Errorf("subject_type %q must be one of %v", c.SubjectType, pluginStackImportSubjects)
	}
	if !rePluginRunbookI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if !rePluginRunbookNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, rePluginRunbookNS)
	}
	required := []string{"import"}
	if pluginStackImportNeedsTarget[c.SubjectType] {
		required = append(required, "targets")
	}
	if err := capOptionalKeys("routes", c.Routes, pluginStackImportRouteOrder, required); err != nil {
		return err
	}
	for _, k := range pluginStackImportRouteOrder {
		if _, ok := c.Routes[k]; !ok {
			continue
		}
		if err := capGatedRoute(m, k, pluginStackImportRoutes[k], c.Routes[k], "a stack-import route", "the import"); err != nil {
			return err
		}
	}
	return nil
}
