// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import "fmt"

// validateAvailabilitySource holds a source to a token subject type, a label in the
// plugin's own namespace and a read key the plugin adds itself: the history of a plugin
// subject is that plugin's data, so the host gates it on that key as well as availability.view.
func validateAvailabilitySource(doc *manifestDoc, c Capability) error {
	if err := token("subject_type", c.SubjectType); err != nil {
		return err
	}
	if !reI18nKey.MatchString(c.LabelKey) {
		return fmt.Errorf("label_key %q is not an i18n key", c.LabelKey)
	}
	if !reNS.MatchString(c.I18nNS) {
		return fmt.Errorf("i18n_ns %q must match %s", c.I18nNS, reNS)
	}
	return addedPermission(doc, c.Permission)
}

// AvailabilitySource returns the declaration of subjectType, and false when no loaded
// plugin records it, which is what makes an uninstalled plugin's history unreadable.
func (r *Registry) AvailabilitySource(subjectType string) (Capability, bool) {
	if subjectType == "" {
		return Capability{}, false
	}
	return r.Provider(KindAvailabilitySource, subjectType)
}

// AvailabilitySources returns every loaded plugin's availability-source declaration.
func (r *Registry) AvailabilitySources() []Capability {
	return r.OfKind(KindAvailabilitySource)
}
