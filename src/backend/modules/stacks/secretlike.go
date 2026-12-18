// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"math"
	"regexp"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/envredact"
)

// The move-to-vault detector. Its twin is src/frontend/resources/utils/secret-likeness.ts and
// both run src/contracts/secretlike/cases.yaml, so a rule changes in both or the tests fail.
var (
	secretLikeName    = regexp.MustCompile(`PASSWORD|PASSWD|PWD|SECRET|TOKEN|KEY|PRIVATE|CREDENTIAL|AUTH|DSN`)
	secretLikeBool    = regexp.MustCompile(`(?i)^(true|false|yes|no|on|off)$`)
	secretLikeNumber  = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
	secretLikeUUID    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	secretLikeURL     = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://([^/?#]*)`)
	secretLikePath    = regexp.MustCompile(`^(/|\./|\.\./|~/|[A-Za-z]:[\\/])\S*$`)
	secretLikeHex     = regexp.MustCompile(`^[0-9a-fA-F]{32,}$`)
	secretLikeImgPath = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*(:[0-9]+)?(/[a-z0-9]+([._-][a-z0-9]+)*)+(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(@sha256:[a-f0-9]{64})?$`)
	secretLikeImgTag  = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*(:(latest|[0-9][A-Za-z0-9_.-]{0,127})(@sha256:[a-f0-9]{64})?|@sha256:[a-f0-9]{64})$`)
)

// secretLikeKeyExempt are names whose value is configuration by convention, never a credential.
var secretLikeKeyExempt = map[string]bool{"TZ": true, "PUID": true, "PGID": true}

// Thresholds of the entropy rule: a random-looking value this long is flagged whatever its name.
const (
	secretLikeMinLength  = 20
	secretLikeMinEntropy = 4.0
)

// SecretLike reports whether a stack variable looks like a credential that belongs in the vault.
// A reference is never flagged; a value whose shape is a credential always is (unless it is a
// reference); then configuration-shaped keys and values are let through; then the name, and
// last a long, random-looking value.
func SecretLike(key, value string) bool {
	v := strings.TrimSpace(value)
	if v == "" || strings.Contains(v, "${") {
		return false
	}
	if envredact.SensitiveValue(v) {
		return true
	}
	upper := strings.ToUpper(strings.TrimSpace(key))
	if secretLikeKeyExempt[upper] || strings.HasSuffix(upper, "_HOST") ||
		strings.HasSuffix(upper, "_PORT") || strings.HasSuffix(upper, "_URL") {
		return false
	}
	if configShaped(v) {
		return false
	}
	if secretLikeName.MatchString(upper) {
		return true
	}
	if strings.ContainsAny(v, " \t") {
		return false
	}
	return secretLikeHex.MatchString(v) || (len(v) >= secretLikeMinLength && shannonEntropy(v) >= secretLikeMinEntropy)
}

// configShaped is a value that reads as configuration: a flag, a number, a UUID, a URL with no
// credentials in it, a path or an image reference.
func configShaped(v string) bool {
	if secretLikeBool.MatchString(v) || secretLikeNumber.MatchString(v) || secretLikeUUID.MatchString(v) {
		return true
	}
	if m := secretLikeURL.FindStringSubmatch(v); m != nil {
		return !strings.Contains(m[1], "@")
	}
	return secretLikePath.MatchString(v) || secretLikeImgPath.MatchString(v) || secretLikeImgTag.MatchString(v)
}

// shannonEntropy is the bits per byte of v.
func shannonEntropy(v string) float64 {
	counts := map[byte]int{}
	for i := 0; i < len(v); i++ {
		counts[v[i]]++
	}
	n := float64(len(v))
	h := 0.0
	for _, c := range counts {
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h
}
