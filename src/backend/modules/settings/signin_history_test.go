// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package settings

import "testing"

func TestValidateSettingValueSignInHistoryDays(t *testing.T) {
	for _, value := range []string{"7", "90", "365", " 30 "} {
		if code, ok := validateSettingValue(settingSignInHistoryDays, value); !ok {
			t.Fatalf("%q rejected with %s", value, code)
		}
	}
	for _, value := range []string{"", "0", "6", "366", "-1", "ninety", "9.5"} {
		code, ok := validateSettingValue(settingSignInHistoryDays, value)
		if ok || code != ErrSettingsSignInHistoryInvalid {
			t.Fatalf("%q: ok=%v code=%s, want rejection with %s", value, ok, code, ErrSettingsSignInHistoryInvalid)
		}
	}
}
