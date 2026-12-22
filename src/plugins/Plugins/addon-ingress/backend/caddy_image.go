// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"regexp"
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

// Caddy with Coraza and the OWASP CRS, built by .github/workflows/caddy-waf-image.yml from
// docker/Dockerfile.caddy-waf. The digest is the multi-arch index digest that workflow prints, pasted
// at release; while it is empty the WAF cannot be enabled, so an unpinned image is never pulled.
const (
	caddyWAFImageRepo   = "ghcr.io/therealmcsparrow/mcharbor-caddy"
	caddyWAFImageTag    = "2.11.9-waf.1"
	caddyWAFImageDigest = "sha256:ba20919b8588cac45dab3702ff1df0744ddd0a399956a15ed63ebcdf43680450"
)

// pinnedCaddyWAFImage is the controller image an environment switches to when the WAF is first
// enabled there, or "" while the release has not pinned a digest. A variable so a test can pin one.
var pinnedCaddyWAFImage = wafImageRef(caddyWAFImageRepo, caddyWAFImageTag, caddyWAFImageDigest)

var (
	imageDigestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	wafTagRe      = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+-waf\.[0-9]+$`)
)

// wafImageRef joins a repository, tag and digest, refusing anything but a well-formed sha256 digest so a
// half-filled pin reads as no image at all.
func wafImageRef(repo, tag, digest string) string {
	if !imageDigestRe.MatchString(digest) || !wafTagRe.MatchString(tag) {
		return ""
	}
	return repo + ":" + tag + "@" + digest
}

// ImageIsWAF reports whether an image reference names a McHarbor Caddy+Coraza build by its tag
// (`2.11.9-waf.N`), which is the only kind of controller a coraza_waf directive may be written for.
func ImageIsWAF(image string) bool {
	if i := strings.IndexByte(image, '@'); i >= 0 {
		image = image[:i]
	}
	slash := strings.LastIndexByte(image, '/')
	colon := strings.LastIndexByte(image, ':')
	if colon <= slash {
		return false
	}
	return wafTagRe.MatchString(image[colon+1:])
}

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
