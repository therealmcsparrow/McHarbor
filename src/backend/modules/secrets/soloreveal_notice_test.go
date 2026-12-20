// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// TestSoloRevealNoticeIsTranslated: the notice administrators receive is written in the language of
// the administrator who moved the switch, in all six languages, and names that administrator.
func TestSoloRevealNoticeIsTranslated(t *testing.T) {
	f := newVaultFixture(t)
	seen := map[string]bool{}
	for _, lang := range i18n.Supported() {
		for _, on := range []bool{true, false} {
			ctx := i18n.WithLang(t.Context(), lang)
			if err := f.h.settings.NotifySoloRevealChanged(ctx, "alice", on); err != nil {
				t.Fatalf("%s on=%v: %v", lang, on, err)
			}
			var title, message string
			if err := f.db.QueryRow(`SELECT title, message FROM in_app_notifications ORDER BY rowid DESC LIMIT 1`).Scan(&title, &message); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(message, "alice") || strings.Contains(message, "%s") {
				t.Fatalf("%s on=%v: message = %q, want the administrator's name filled in", lang, on, message)
			}
			if lang != i18n.EN && (title == i18n.T(i18n.EN, MsgSecretSoloRevealOnTitle) || title == i18n.T(i18n.EN, MsgSecretSoloRevealOffTitle)) {
				t.Fatalf("%s on=%v: title %q is still English", lang, on, title)
			}
			seen[title] = true
		}
	}
	if len(seen) != 12 {
		t.Fatalf("got %d distinct titles, want 12 (six languages, on and off)", len(seen))
	}
}
