// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

import "testing"

// TestEveryLanguageCoversEveryCode fails when a code is added to English without all five translations.
func TestEveryLanguageCoversEveryCode(t *testing.T) {
	for _, lang := range []Lang{NL, DE, ES, FR, PT} {
		for _, code := range Codes() {
			if translations[lang][code] == "" {
				t.Errorf("%s has no %s", lang, code)
			}
		}
		if len(translations[lang]) != len(en) {
			t.Errorf("%s carries %d codes, English %d", lang, len(translations[lang]), len(en))
		}
	}
}
