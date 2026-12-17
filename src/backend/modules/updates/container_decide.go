// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	scanc "github.com/therealmcsparrow/mcharbor/core/contracts/scan"
)

// Reasons a history row records. The frontend translates them, so they are a
// closed set and never free text.
const (
	ReasonUpdated     = "updated"
	ReasonPulled      = "pulled"
	ReasonOverride    = "override"
	ReasonCooldown    = "cooldown"
	ReasonScanGate    = "scan_gate"
	ReasonScanFailed  = "scan_failed"
	ReasonCheckFailed = "check_failed"
	ReasonApplyFailed = "apply_failed"
	// ReasonHealthFailed is an update whose new container failed its health wait.
	ReasonHealthFailed = "health_failed"
	// ReasonRolledBackPreviously holds a digest this policy already rolled back on the container.
	ReasonRolledBackPreviously = "rolled_back_previously"
)

// VulnCounts is the part of a scan a gate compares.
type VulnCounts = scanc.VulnCounts

// matchesList reports whether name matches a stored comma-separated list of
// names or globs; "*" or an empty list matches everything.
func matchesList(pattern, name string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || pattern == "*" {
		return true
	}
	for _, p := range strings.Split(pattern, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p == name {
			return true
		}
		if ok, err := path.Match(p, name); err == nil && ok {
			return true
		}
	}
	return false
}

// matchesImage applies the image pattern to the full reference and to the
// repository alone, so "nginx" matches "nginx:1.27" as an operator expects.
func matchesImage(pattern, image string) bool {
	if matchesList(pattern, image) {
		return true
	}
	repo, _, ok := updatableRef(image)
	return ok && matchesList(pattern, repo)
}

// updatableRef splits an image reference into repository and tag, and refuses the
// references a digest update cannot move: an image ID, and a reference pinned by
// digest, which the operator fixed on purpose.
func updatableRef(image string) (repo, tag string, ok bool) {
	image = strings.TrimSpace(image)
	if image == "" || strings.HasPrefix(image, "sha256:") || strings.Contains(image, "@") {
		return "", "", false
	}
	slash := strings.LastIndex(image, "/")
	if colon := strings.LastIndex(image, ":"); colon > slash {
		return image[:colon], image[colon+1:], true
	}
	return image, "latest", true
}

// candidateRef names the exact image a run would move to, so a scan and the
// cooldown both refer to that digest rather than to a tag that can move again.
func candidateRef(repo, digest string) string {
	return repo + "@" + digest
}

// cooldownUntil is when a candidate first seen at firstSeen may be applied.
func cooldownUntil(g PolicyGates, firstSeen time.Time) time.Time {
	return firstSeen.Add(time.Duration(g.MinImageAgeHours) * time.Hour)
}

// inCooldown reports whether the candidate is still too new to apply.
func inCooldown(g PolicyGates, firstSeen, now time.Time) bool {
	return g.MinImageAgeHours > 0 && now.Before(cooldownUntil(g, firstSeen))
}

// scanGateRefuses compares the candidate's scan with the running image's. A gate
// refuses only what the update would add, so an image that is already vulnerable
// can still move to one that is no worse.
func scanGateRefuses(gate string, base, cand VulnCounts) bool {
	switch gate {
	case ScanGateNoNewCritical:
		return cand.Critical > base.Critical
	case ScanGateNoNewHigh:
		return cand.Critical > base.Critical || cand.High > base.High
	default:
		return false
	}
}

// Update strategies. latest and digest follow new builds of the container's own
// tag; semver also moves the container to a newer tag of the same major version.
const (
	StrategyLatest = "latest"
	StrategyDigest = "digest"
	StrategySemver = "semver"
)

// validStrategy accepts the three strategies the update_policies CHECK allows.
func validStrategy(s string) bool {
	return s == "" || s == StrategyLatest || s == StrategyDigest || s == StrategySemver
}

// tagShape is a version tag split into the parts a move must keep: its "v"
// prefix, how many numeric components it has, and its suffix such as -alpine.
type tagShape struct {
	prefix string
	nums   []int
	suffix string
}

var versionTag = regexp.MustCompile(`^(v?)(\d{1,9})(?:\.(\d{1,9}))?(?:\.(\d{1,9}))?(-[0-9A-Za-z][0-9A-Za-z._-]*)?$`)

func parseTagShape(tag string) (tagShape, bool) {
	m := versionTag.FindStringSubmatch(tag)
	if m == nil {
		return tagShape{}, false
	}
	shape := tagShape{prefix: m[1], suffix: m[5]}
	for _, part := range m[2:5] {
		if part == "" {
			break
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return tagShape{}, false
		}
		shape.nums = append(shape.nums, n)
	}
	return shape, true
}

// nextSemverTag picks the highest tag newer than current with the same shape and
// the same major version, so 1.4-alpine may become 1.6-alpine but never 2.0-alpine,
// 1.6 or 1.6-bookworm. A one-component tag such as "16" is all major and never moves.
func nextSemverTag(current string, tags []string) (string, bool) {
	cur, ok := parseTagShape(current)
	if !ok || len(cur.nums) < 2 {
		return "", false
	}
	best, bestShape := "", cur
	for _, tag := range tags {
		s, ok := parseTagShape(tag)
		if !ok || s.prefix != cur.prefix || s.suffix != cur.suffix || len(s.nums) != len(cur.nums) || s.nums[0] != cur.nums[0] {
			continue
		}
		if compareNums(s.nums, bestShape.nums) > 0 {
			best, bestShape = tag, s
		}
	}
	return best, best != ""
}

func compareNums(a, b []int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] > b[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}
