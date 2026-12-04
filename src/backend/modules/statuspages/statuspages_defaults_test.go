// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

// defaultAccess lets the seeded test environment through, as an editor with the view keys would.
func defaultAccess() EnvAccess {
	return fakeAccess{allow: map[string]bool{"env-1": true, "nope": true}}
}
