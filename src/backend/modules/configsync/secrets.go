// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"regexp"
	"strings"
)

// secretReferenceRe is a value that is exactly one vault reference, with the
// vault's own name grammar (core/secrets nameRe).
var secretReferenceRe = regexp.MustCompile(`^\$\{secret:[A-Z][A-Z0-9_]{0,63}\}$`)

// secretNameUnsafe is everything a vault secret name may not contain.
var secretNameUnsafe = regexp.MustCompile(`[^A-Z0-9_]+`)

// IsSecretReference reports whether value is a single ${secret:NAME} reference.
func IsSecretReference(value string) bool {
	return secretReferenceRe.MatchString(strings.TrimSpace(value))
}

// SecretReference turns a variable name into the reference an export writes in
// place of its value, so the file names where the value should come from.
func SecretReference(name string) string {
	n := secretNameUnsafe.ReplaceAllString(strings.ToUpper(name), "_")
	n = strings.Trim(n, "_")
	if n == "" || n[0] < 'A' || n[0] > 'Z' {
		n = "S_" + n
	}
	if len(n) > 64 {
		n = n[:64]
	}
	return "${secret:" + n + "}"
}
