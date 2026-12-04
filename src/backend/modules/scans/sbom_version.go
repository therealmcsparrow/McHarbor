// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"strings"
	"unicode"
)

// CompareVersions orders two package versions from any ecosystem an SBOM
// carries — semver, Debian, Alpine, RPM, Python — returning -1, 0 or 1.
//
// No single grammar fits them all, so it compares runs: digit runs
// numerically (any length, no overflow), letter runs as strings, with a
// numeric run above a letter run. When one side runs out, a trailing letter
// run means a prerelease (1.0.0-rc1 < 1.0.0) and a trailing number means a
// later release (1.0.1 > 1.0). A Debian epoch ("2:1.0") is compared first.
func CompareVersions(a, b string) int {
	ea, ra := splitEpoch(normalizeVersion(a))
	eb, rb := splitEpoch(normalizeVersion(b))
	if c := compareNumeric(ea, eb); c != 0 {
		return c
	}
	ta, tb := versionTokens(ra), versionTokens(rb)
	for i := 0; i < len(ta) && i < len(tb); i++ {
		if c := compareToken(ta[i], tb[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(ta) == len(tb):
		return 0
	case len(ta) > len(tb):
		return tailOrder(ta[len(tb)])
	default:
		return -tailOrder(tb[len(ta)])
	}
}

// VersionBelow reports whether installed sorts strictly before limit. An
// empty limit matches everything, which is the "any version" search.
func VersionBelow(installed, limit string) bool {
	if strings.TrimSpace(limit) == "" {
		return true
	}
	return CompareVersions(installed, limit) < 0
}

type versionToken struct {
	text    string
	numeric bool
}

func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 1 && (v[0] == 'v' || v[0] == 'V') && v[1] >= '0' && v[1] <= '9' {
		v = v[1:]
	}
	return v
}

// splitEpoch peels a leading "<digits>:" off; a version without one has
// epoch "0", which is what Debian and RPM both assume.
func splitEpoch(v string) (string, string) {
	idx := strings.IndexByte(v, ':')
	if idx <= 0 {
		return "0", v
	}
	for _, r := range v[:idx] {
		if r < '0' || r > '9' {
			return "0", v
		}
	}
	return v[:idx], v[idx+1:]
}

func versionTokens(v string) []versionToken {
	var out []versionToken
	var cur strings.Builder
	curNumeric := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, versionToken{text: cur.String(), numeric: curNumeric})
			cur.Reset()
		}
	}
	for _, r := range v {
		isDigit := r >= '0' && r <= '9'
		isLetter := unicode.IsLetter(r)
		if !isDigit && !isLetter {
			flush()
			continue
		}
		if cur.Len() > 0 && isDigit != curNumeric {
			flush()
		}
		curNumeric = isDigit
		cur.WriteRune(unicode.ToLower(r))
	}
	flush()
	return out
}

func compareToken(a, b versionToken) int {
	switch {
	case a.numeric && b.numeric:
		return compareNumeric(a.text, b.text)
	case a.numeric:
		return 1
	case b.numeric:
		return -1
	default:
		return strings.Compare(a.text, b.text)
	}
}

// compareNumeric compares two digit strings of any length without parsing,
// so a 30-digit build number cannot overflow.
func compareNumeric(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// tailOrder is the sign of the longer version when its next token is t.
func tailOrder(t versionToken) int {
	if t.numeric {
		return 1
	}
	return -1
}
