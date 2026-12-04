// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"fmt"
	"regexp"
	"sort"
)

// WarningSecretMissing is the code of a warning for a ${secret:NAME} reference
// no vault secret answers at the document's scope.
const WarningSecretMissing = "secret_missing"

// EnvironmentLister lists environment ids, so the service can ask RBAC whether a
// caller holds a key on an environment that has no resource of a kind yet.
type EnvironmentLister interface {
	EnvironmentIDs(ctx context.Context) ([]string, error)
}

// SecretChecker reports whether a vault secret is visible at a scope. It answers
// existence only; the value never crosses this boundary.
type SecretChecker interface {
	SecretVisible(ctx context.Context, name, environmentID, stackName string) (bool, error)
}

// SecretReferencing is implemented by a kind whose documents may carry vault
// references; SecretStack names the stack scope a document of that name resolves at.
type SecretReferencing interface {
	SecretStack(name string) string
}

// Options are the optional collaborators a service is wired with.
type Options struct {
	Environments EnvironmentLister
	Secrets      SecretChecker
	// Git reads the configuration repository; nil leaves the Git source off.
	Git GitReader
}

// Warning is a plan finding that does not block an apply.
type Warning struct {
	Code   string `json:"code"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Field  string `json:"field,omitempty"`
	Secret string `json:"secret,omitempty"`
}

var secretRefScanRe = regexp.MustCompile(`\$\{secret:([A-Z][A-Z0-9_]{0,63})\}`)

// scanReferences maps each distinct secret name in a spec to the first spec path
// that carries it. A reference preceded by "$" is an escaped literal, as in the vault.
func scanReferences(prefix string, v any, out map[string]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			scanReferences(p, child, out)
		}
	case []any:
		for _, child := range t {
			scanReferences(prefix, child, out)
		}
	case string:
		for _, m := range secretRefScanRe.FindAllStringSubmatchIndex(t, -1) {
			if m[0] > 0 && t[m[0]-1] == '$' {
				continue
			}
			name := t[m[2]:m[3]]
			if cur, ok := out[name]; !ok || prefix < cur {
				out[name] = prefix
			}
		}
	}
}

// secretWarnings returns a warning for every reference in the valid documents
// of referencing kinds that the checker cannot see at the document's scope.
func (s *Service) secretWarnings(ctx context.Context, docs []desiredDoc) ([]Warning, error) {
	if s.secrets == nil {
		return nil, nil
	}
	var out []Warning
	for _, d := range docs {
		k, ok := s.byKey[normalizeKind(d.Kind)]
		if !ok || d.Err != nil || d.ExportOnly {
			continue
		}
		ref, ok := k.(SecretReferencing)
		if !ok {
			continue
		}
		found := map[string]string{}
		scanReferences("", d.Prepared.Spec, found)
		names := make([]string, 0, len(found))
		for n := range found {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			visible, err := s.secrets.SecretVisible(ctx, n, d.Prepared.EnvironmentID, ref.SecretStack(d.Name))
			if err != nil {
				return nil, fmt.Errorf("checking secret reference %s: %w", n, err)
			}
			if !visible {
				out = append(out, Warning{Code: WarningSecretMissing, Kind: d.Kind, Name: d.Name, Field: found[n], Secret: n})
			}
		}
	}
	return out, nil
}
