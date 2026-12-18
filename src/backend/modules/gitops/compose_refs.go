// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"errors"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// composeReferences returns every `${secret:...}` a Compose file can hand to a container: in its
// raw text, and in each YAML string once decoded (so `"\x24..."` escapes count) and once more after
// Compose's own interpolation (`$$`, defaults, and a variable that may itself hold a `$`).
func composeReferences(compose string) ([]string, error) {
	var out []string
	add := func(text string) {
		for _, ref := range secrets.ReferencesIn(text) {
			if !slices.Contains(out, ref) {
				out = append(out, ref)
			}
		}
	}
	add(compose)
	add(interpolate(compose))
	// Every document counts: a `---` must not hide a later one from the scan. A file with more
	// documents than the bound is refused whole rather than scanned in part. Text that stops
	// parsing is left to the raw scans above; Compose refuses it too.
	dec := yaml.NewDecoder(strings.NewReader(compose))
	for n := 0; ; n++ {
		doc, more := nextDocument(dec)
		if !more {
			return out, nil
		}
		if n == maxComposeDocuments {
			return out, errComposeTooManyDocuments
		}
		walkScalars(doc, func(v string) {
			add(v)
			add(interpolate(v))
		})
	}
}

// nextDocument decodes the next YAML document. io.EOF ends the file; text that stops parsing ends
// the decode too, which is safe because the raw scans already read it and Compose refuses it.
func nextDocument(dec *yaml.Decoder) (*yaml.Node, bool) {
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, false
	}
	return &doc, true
}

// maxComposeDocuments bounds the YAML documents one Compose file is decoded into.
const maxComposeDocuments = 64

// errComposeTooManyDocuments refuses a Compose file with more than maxComposeDocuments documents.
var errComposeTooManyDocuments = errors.New("gitops: the compose file has too many YAML documents to check")

// walkScalars calls fn with every scalar, keys included. Aliases are not followed: the node they
// name is visited where it is defined.
func walkScalars(n *yaml.Node, fn func(string)) {
	if n == nil {
		return
	}
	if n.Kind == yaml.ScalarNode {
		fn(n.Value)
	}
	for _, c := range n.Content {
		walkScalars(c, fn)
	}
}

// interpolate over-approximates what Compose makes of s: `$$` becomes `$`, a reference stays
// itself, and any variable becomes a `$` (it might hold one) followed by its default or
// alternative text, so text glued after it is read the way a container could receive it.
func interpolate(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '$' || i+1 >= len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		next := s[i+1]
		switch {
		case next == '$':
			b.WriteByte('$')
			i += 2
		case next == '{':
			end := matchBrace(s, i+1)
			if end < 0 {
				b.WriteString(s[i:])
				return b.String()
			}
			b.WriteString(expansion(s[i+2 : end]))
			i = end + 1
		case isNameChar(next):
			j := i + 1
			for j < len(s) && isNameChar(s[j]) {
				j++
			}
			b.WriteByte('$')
			i = j
		default:
			b.WriteByte('$')
			i++
		}
	}
	return b.String()
}

// expansion is what `${inner}` can become.
func expansion(inner string) string {
	if strings.HasPrefix(inner, "secret:") {
		return "${" + inner + "}"
	}
	j := 0
	for j < len(inner) && isNameChar(inner[j]) {
		j++
	}
	rest := inner[j:]
	for _, op := range []string{":-", ":?", ":+", "-", "?", "+"} {
		if strings.HasPrefix(rest, op) {
			return "$" + interpolate(rest[len(op):])
		}
	}
	return "$"
}

// matchBrace returns the index of the `}` closing the `{` at open, or -1.
func matchBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isNameChar(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
