// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/url"
	"strings"
	"testing"
	"testing/quick"
)

func TestValidPodRefTable(t *testing.T) {
	good := []string{"web", "p1", "a", "my-pod_2.blue", strings.Repeat("a", 128)}
	bad := []string{"", "-web", ".web", "_web", "a/b", "..", "a b", "web?x", "a%2Fb", strings.Repeat("a", 129), "pod\n"}
	for _, s := range good {
		if !validPodRef(s) {
			t.Errorf("%q should be accepted", s)
		}
	}
	for _, s := range bad {
		if validPodRef(s) {
			t.Errorf("%q should be refused", s)
		}
	}
}

// Whatever string is offered, an accepted reference is one path segment that
// needs no escaping, so it can never walk to another libpod endpoint.
func TestValidPodRefProperty(t *testing.T) {
	prop := func(s string) bool {
		if !validPodRef(s) {
			return true
		}
		return url.PathEscape(s) == s && !strings.Contains(s, "/") && !strings.HasPrefix(s, ".") && len(s) <= 128
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 20000}); err != nil {
		t.Fatal(err)
	}
	ascii := func(b []byte) bool {
		s := make([]byte, len(b))
		for i, c := range b {
			s[i] = " ./-_azAZ09?#%"[int(c)%14]
		}
		return prop(string(s))
	}
	if err := quick.Check(ascii, &quick.Config{MaxCount: 20000}); err != nil {
		t.Fatal(err)
	}
}

func TestPodActionsAreClosed(t *testing.T) {
	for _, a := range []string{"start", "stop", "restart", "pause", "unpause", "kill"} {
		if !validPodAction(a) {
			t.Errorf("%s refused", a)
		}
	}
	for _, a := range []string{"", "rm", "Start", "exec", "../start"} {
		if validPodAction(a) {
			t.Errorf("%s accepted", a)
		}
	}
}
