// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"strconv"
	"strings"
)

// pinnedCaddyImage is the controller image new installs create: a version tag AND the digest of its
// multi-arch index, so the tag cannot move under a pull and a cached older image is never reused.
// Global `metrics { per_host }` arrived in Caddy 2.9.0 (caddyserver/caddy#6531); 2.10.2 is the newest
// 2.10 release at the time of writing.
const pinnedCaddyImage = "caddy:2.10.2@sha256:c3d7ee5d2b11f9dc54f947f68a734c84e9c9666c92c88a7f30b9cba5da182adb"

// perHostMinMinor is the first 2.x minor release whose Caddyfile has the per_host metrics option.
const perHostMinMinor = 9

// ImageSupportsPerHost reports whether an image reference names a Caddy 2.9 or newer by its tag. A
// floating tag such as `caddy:2`, or no tag, says nothing about the version and reads as unsupported,
// which keeps controllers installed before this release on the Caddyfile they already run.
func ImageSupportsPerHost(image string) bool {
	if i := strings.IndexByte(image, '@'); i >= 0 {
		image = image[:i]
	}
	slash := strings.LastIndexByte(image, '/')
	colon := strings.LastIndexByte(image, ':')
	if colon <= slash {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(image[colon+1:], "v"), ".")
	if len(parts) < 2 {
		return false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	return major > 2 || (major == 2 && minor >= perHostMinMinor)
}
