// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

import (
	"net/http/httptest"
	"testing"
)

func TestEveryLanguageCarriesEveryCode(t *testing.T) {
	for code := range translations[EN] {
		for lang, msgs := range translations {
			if msgs[code] == "" {
				t.Errorf("%s has no text for %s", lang, code)
			}
		}
	}
	for lang, msgs := range translations {
		if len(msgs) != len(translations[EN]) {
			t.Errorf("%s carries %d codes, English %d", lang, len(msgs), len(translations[EN]))
		}
	}
}

func TestFromRequestPicksFirstSupported(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Language", "sv-SE, de-DE;q=0.8, en;q=0.5")
	if got := FromRequest(r); got != DE {
		t.Fatalf("got %s, want de", got)
	}
	if T(Lang("xx"), ErrNotPodman) != translations[EN][ErrNotPodman] {
		t.Fatal("unknown language must fall back to English")
	}
}
