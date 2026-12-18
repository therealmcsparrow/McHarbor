// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/envredact"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// parseEnvFile reads a dotenv file: KEY=VALUE lines, comments, an optional `export`, and one
// pair of matching quotes around a value. A line that is not a pair is ignored.
func parseEnvFile(content string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		key, value, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !found || !envKeyPattern.MatchString(key) {
			continue
		}
		value = strings.TrimSpace(value)
		if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		out[key] = value
	}
	return out
}

// allListed reports whether every reference in v, as written and after interpolation, is a vault
// name on allowed. An external reference is never taken from a push here.
func allListed(v string, allowed []string) bool {
	refs := append(secrets.ReferencesIn(v), secrets.ReferencesIn(interpolate(v))...)
	if len(refs) == 0 {
		return false
	}
	for _, ref := range refs {
		if secrets.ValidateName(ref) != nil || !slices.Contains(allowed, ref) {
			return false
		}
	}
	return true
}

// isVaultRef reports whether a stored value is a link to a vault secret.
func isVaultRef(v string) bool { return strings.HasPrefix(strings.TrimSpace(v), "${secret:") }

// isMaskedValue reports a value that is a redaction placeholder rather than a real value.
func isMaskedValue(v string) bool {
	return strings.Contains(v, envredact.Marker) || (v != "" && strings.Trim(v, "•") == "")
}

// mergeGitEnv overlays the variables read from the repository's env file onto the stack's stored
// ones. A key the file does not name is left alone. A key the stack links to a vault secret keeps
// its link. A vault reference the repository introduces is stored only when every secret it names
// is on the stack's allow-list (allowed), which someone holding secrets.use set; the save records
// it as a link. Any other new reference, and a masked value, comes back as a conflict.
func mergeGitEnv(stored, file map[string]string, allowed []string) (map[string]string, []string) {
	merged := make(map[string]string, len(stored)+len(file))
	for k, v := range stored {
		merged[k] = v
	}
	var conflicts []string
	for k, v := range file {
		switch {
		case isMaskedValue(v):
			conflicts = append(conflicts, k+" (masked value in the file)")
		case strings.Contains(v, "${secret:") && v != stored[k] && !allListed(v, allowed):
			// Whoever can push chooses this text, and a stack resolves a vault reference at deploy
			// without asking who linked it, so only an operator in McHarbor may set one.
			conflicts = append(conflicts, k+" (vault reference from the repository ignored: link it in McHarbor)")
		case isVaultRef(stored[k]) && v != stored[k]:
			conflicts = append(conflicts, k+" (kept the vault link)")
		default:
			merged[k] = v
		}
	}
	sort.Strings(conflicts)
	return merged, conflicts
}
