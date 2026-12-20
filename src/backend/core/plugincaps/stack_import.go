// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"slices"
)

// The orchestrators a stack-import may claim: the stack types the host importer reads and cannot
// create itself. A compose stack is the host's own, so no plugin may claim it.
const (
	StackImportSwarm      = "swarm"
	StackImportKubernetes = "kubernetes"
)

// StackImportSubjects is the closed set of subject types a stack-import may declare.
var StackImportSubjects = []string{StackImportSwarm, StackImportKubernetes}

// StackImportRoutes fixes the routes a stack-import names: import stores one stack without
// starting anything, targets lists what the requester may store it on (a Kubernetes cluster).
var StackImportRoutes = map[string]string{"import": "POST", "targets": "GET"}

var stackImportRouteOrder = []string{"import", "targets"}

// stackImportNeedsTarget names the subjects whose import goes to a target the operator picks from
// the plugin's own list rather than to the environment alone.
var stackImportNeedsTarget = map[string]bool{StackImportKubernetes: true}

// StackImportNeedsTarget reports whether an import of subject needs a target from the targets route.
func StackImportNeedsTarget(subject string) bool {
	return stackImportNeedsTarget[subject]
}

// validateStackImport holds a stack importer to its own gated routes and to a subject the host
// importer knows. The host calls the routes in-process as the operator applying the import, so the
// plugin's own key decides whether that person may record a stack, and a public or ungated route
// would let an import write into the plugin with no one's permission.
func validateStackImport(doc *manifestDoc, c Capability) error {
	if !slices.Contains(StackImportSubjects, c.SubjectType) {
		return fmt.Errorf("subject_type %q must be one of %v", c.SubjectType, StackImportSubjects)
	}
	if !reI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if !reNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, reNS)
	}
	required := []string{"import"}
	if stackImportNeedsTarget[c.SubjectType] {
		required = append(required, "targets")
	}
	if err := optionalKeys("routes", c.Routes, stackImportRouteOrder, required); err != nil {
		return err
	}
	for _, k := range stackImportRouteOrder {
		if _, ok := c.Routes[k]; !ok {
			continue
		}
		if err := gatedRoute(doc, k, StackImportRoutes[k], c.Routes[k], "a stack-import route", "the import"); err != nil {
			return err
		}
	}
	return nil
}

// StackImporters returns every loaded plugin's stack-import for subject, in slug order, so the
// importer offers each provider of a Swarm or Kubernetes stack without naming one. Empty when none
// is loaded: the importer then refuses the stack with a reason.
func (r *Registry) StackImporters(subject string) []Capability {
	out := []Capability{}
	for _, c := range r.OfKind(KindStackImport) {
		if c.SubjectType == subject {
			out = append(out, c)
		}
	}
	return out
}
