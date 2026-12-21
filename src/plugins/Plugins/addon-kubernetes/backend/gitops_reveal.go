// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"regexp"
	"strings"

	"sigs.k8s.io/yaml"
)

// A reveal shows Helm values to an operator who holds kubernetes.gitops.manage, but a value whose
// key names a credential stays hidden even then: the reveal answers "what changed", never
// "what is the password".

// maskedValue stands in for a credential inside revealed values.
const maskedValue = "[redacted]"

var (
	reSecretKey = regexp.MustCompile(`(?i)(pass(word|wd|phrase)?|pwd|secret|token|credential|apikey|api[-_]?key|private[-_]?key|access[-_]?key|signing[-_]?key|auth|bearer|cert|dsn|connection[-_]?string|jwt|cookie|salt|key$)`)
	// reParamValue matches the value of a Helm parameter, whose key sits in the sibling name field.
	reParamValue = regexp.MustCompile(`^(.*\.parameters\[\d+\])\.value$`)
	reIndex      = regexp.MustCompile(`\[\d+\]`)
	// reValuesBlob matches the one Helm field that holds a whole YAML document as a string.
	reValuesBlob = regexp.MustCompile(`^spec\.(source|sources\[\d+\])\.helm\.values$`)
)

// secretKeyName reports whether a map key names a credential.
func secretKeyName(key string) bool { return reSecretKey.MatchString(key) }

// secretPath reports whether any key along a dotted leaf path names a credential.
func secretPath(path string) bool {
	for _, seg := range strings.Split(reIndex.ReplaceAllString(path, ""), ".") {
		if secretKeyName(seg) {
			return true
		}
	}
	return false
}

// maskTree replaces every value under a credential-named key and reports whether it changed anything.
func maskTree(v any) (any, bool) {
	changed := false
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			if secretKeyName(k) {
				if _, nested := child.(map[string]any); !nested {
					node[k], changed = maskedValue, true
					continue
				}
			}
			if masked, c := maskTree(child); c {
				node[k], changed = masked, true
			}
		}
	case []any:
		for i, child := range node {
			if masked, c := maskTree(child); c {
				node[i], changed = masked, true
			}
		}
	}
	return v, changed
}

// maskValuesYAML masks the credentials of a values document held as a YAML string. A document that
// does not parse comes back as ok=false so the caller hides it whole.
func maskValuesYAML(doc string) (string, bool) {
	var tree any
	if err := yaml.Unmarshal([]byte(doc), &tree); err != nil {
		return "", false
	}
	masked, _ := maskTree(tree)
	out, err := yaml.Marshal(masked)
	if err != nil {
		return "", false
	}
	return strings.TrimRight(string(out), "\n"), true
}

// revealField decides how one Helm-values field is shown on a reveal: the values, with credentials
// masked, or hidden whole when it cannot be masked reliably.
func revealField(f *ArgoFieldDiff, target, live map[string]any) {
	if m := reParamValue.FindStringSubmatch(f.Path); m != nil {
		for _, side := range []map[string]any{target, live} {
			if name, ok := side[m[1]+".name"].(string); ok && secretKeyName(name) {
				f.Target, f.Live, f.Redacted = "", "", true
				return
			}
		}
		return
	}
	if reValuesBlob.MatchString(f.Path) {
		for _, side := range []struct {
			leaves map[string]any
			out    *string
		}{{target, &f.Target}, {live, &f.Live}} {
			raw, present := side.leaves[f.Path]
			if !present {
				continue
			}
			doc, isString := raw.(string)
			masked, ok := maskValuesYAML(doc)
			if !isString || !ok {
				f.Target, f.Live, f.Redacted = "", "", true
				return
			}
			*side.out = renderLeaf(masked)
		}
		return
	}
	if secretPath(f.Path) {
		f.Target, f.Live, f.Redacted = "", "", true
	}
}
