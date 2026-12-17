// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package useragent reduces a User-Agent header to a short browser family, so a sign-in list
// can say "Firefox" and a browser update does not read as a new device.
//
// Layer: prims.
package useragent

import "strings"

// families is checked in order: Edge and Opera also carry "Chrome/", and every WebKit browser
// carries "Safari/", so the more specific token must win.
var families = []struct {
	token string
	name  string
}{
	{"edg/", "Edge"},
	{"edga/", "Edge"},
	{"edgios/", "Edge"},
	{"opr/", "Opera"},
	{"opera", "Opera"},
	{"firefox/", "Firefox"},
	{"fxios/", "Firefox"},
	{"crios/", "Chrome"},
	{"chrome/", "Chrome"},
	{"chromium/", "Chrome"},
	{"safari/", "Safari"},
	{"mcharbor-cli/", "McHarbor CLI"},
	{"curl/", "curl"},
}

// Browser returns the browser family of ua, "Other" for an agent it does not know and "" for
// an empty one.
func Browser(ua string) string {
	lower := strings.ToLower(strings.TrimSpace(ua))
	if lower == "" {
		return ""
	}
	for _, f := range families {
		if strings.Contains(lower, f.token) {
			return f.name
		}
	}
	return "Other"
}

// SameFamily reports whether a and b are the same known browser family; an empty agent never
// matches, because it says nothing about which browser signed in.
func SameFamily(a, b string) bool {
	fa := Browser(a)
	return fa != "" && fa == Browser(b)
}
