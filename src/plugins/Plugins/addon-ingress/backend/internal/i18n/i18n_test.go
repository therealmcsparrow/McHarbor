// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

import "testing"

// TestEveryCodeIsTranslated keeps the five non-English catalogues complete.
func TestEveryCodeIsTranslated(t *testing.T) {
	for _, lang := range []Lang{NL, DE, ES, FR, PT} {
		for code, english := range en {
			got, ok := translations[lang][code]
			if !ok || got == "" || got == english {
				t.Errorf("%s: %s is missing or English", lang, code)
			}
		}
	}
	if T(DE, ErrPortInUse) == en[ErrPortInUse] {
		t.Fatal("T must answer in the caller's language")
	}
}
