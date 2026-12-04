// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "testing"

func TestComposeUsesRepository(t *testing.T) {
	compose := "services:\n  web:\n    image: \"Registry.example.com:5000/team/app:1.2\"\n  db:\n    image: postgres@sha256:abc\n"
	for repo, want := range map[string]bool{
		"registry.example.com:5000/team/app": true,
		"postgres":                           true,
		"registry.example.com:5000/team/ap":  false,
		"team/app":                           false,
		"":                                   false,
	} {
		if got := composeUsesRepository(compose, repo); got != want {
			t.Errorf("composeUsesRepository(%q) = %v, want %v", repo, got, want)
		}
	}
}
