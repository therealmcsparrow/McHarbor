// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"regexp"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// redactedMarker replaces a resolved secret value in a run log.
const redactedMarker = "[redacted]"

// secretRefName matches every `${secret:NAME}` with the vault's name grammar.
// It also matches an escaped `$${secret:NAME}`, so the scope check sees a
// superset of what the resolver will substitute, never less.
var secretRefName = regexp.MustCompile(`\$\{secret:([A-Z][A-Z0-9_]{0,63})\}`)

// secretArgWords mark a build argument whose value must come from the vault.
var secretArgWords = []string{"PASSWORD", "TOKEN", "SECRET", "KEY", "CREDENTIAL"}

// secretNames returns the distinct secret names value references.
func secretNames(value string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range secretRefName.FindAllStringSubmatch(value, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// isSecretArgName reports whether a build argument's name says it carries a
// credential, so a literal value for it would be stored and shown in clear.
func isSecretArgName(name string) bool {
	upper := strings.ToUpper(name)
	for _, w := range secretArgWords {
		if strings.Contains(upper, w) {
			return true
		}
	}
	return false
}

// referencesSecret reports whether saving in would let its builds read the
// vault, which is what the secrets.reveal check on save is about.
func referencesSecret(in DefinitionInput) bool {
	if secrets.ContainsReference(in.GitTokenRef) {
		return true
	}
	for _, v := range in.BuildArgs {
		if secrets.ContainsReference(v) {
			return true
		}
	}
	return false
}

// redactValues replaces every value in text with redactedMarker; values are
// expected longest first, so a secret that contains another is cut whole.
func redactValues(text string, values []string) string {
	for _, v := range values {
		if v != "" {
			text = strings.ReplaceAll(text, v, redactedMarker)
		}
	}
	return text
}
