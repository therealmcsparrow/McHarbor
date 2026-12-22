// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// Reasons a value is left as it is and counted as failed. Each is a fixed string, so a log
// line built from one can never carry a value.
var (
	errVaultValueOutsideVault = errors.New("a vault (v2a) value outside the vault")
	errPlainValueInVault      = errors.New("a non-vault (v2) value in a vault row")
	errMissingAAD             = errors.New("vault row has no secret id")
	errNested                 = errors.New("value decrypts to another sealed value")
	errRoundTrip              = errors.New("re-sealed value does not open to the same plaintext")
	errNotRingSealed          = errors.New("no key ring: value would not be sealed under a data key")
	errNotJSONMap             = errors.New("column is not a JSON object")
	errNotJSON                = errors.New("declared JSON column is not JSON")
	errOpen                   = errors.New("value does not open")
)

// failReason maps an error to the fixed reason a log line names; the underlying error text is
// never logged, since a parser error can quote part of its input.
func failReason(err error) string {
	switch {
	case errors.Is(err, encryption.ErrUnknownKid):
		return "unknown key id"
	case errors.Is(err, encryption.ErrAADRequired):
		return "associated data required"
	}
	for _, known := range []error{errVaultValueOutsideVault, errPlainValueInVault, errMissingAAD, errNested, errRoundTrip, errNotRingSealed, errNotJSONMap, errNotJSON} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return errOpen.Error()
}

// resealer re-seals one batch's values under the data key that was active when the batch began.
type resealer struct {
	enc    *encryption.Service
	active string
}

// result is what happened to one cell: its new value when changed, the kids its old values were
// under (for the retire check), and the first failure.
type result struct {
	value   string
	changed bool
	kids    []string
	err     error
	// unconverted counts sealed values inside a plugin cell that the sweep cannot reach.
	unconverted bool
}

// stale reports whether a value's kid and format are not what the column should hold now.
func (rs resealer) stale(kid, format string, vault bool) bool {
	if vault {
		return format != "v2a" || kid != rs.active
	}
	return format != "v2" || kid != rs.active
}

// plain re-seals one whole value of a non-vault column as v2 under the active key. Plaintext
// and current values are returned unchanged.
func (rs resealer) plain(v string) result {
	kid, format := encryption.KidOf(v)
	r := result{value: v}
	if format == "" {
		return r
	}
	if kid != "" && kid != rs.active {
		r.kids = []string{kid}
	}
	if !rs.stale(kid, format, false) {
		return r
	}
	if format == "v2a" {
		r.err = errVaultValueOutsideVault
		return r
	}
	if r.err = rs.known(kid); r.err != nil {
		return r
	}
	opened, err := rs.enc.Decrypt(v)
	if err != nil {
		r.err = err
		return r
	}
	r.value, r.err = rs.seal(opened, func(p string) (string, error) { return rs.enc.Encrypt(p) },
		func(s string) (string, error) { return rs.enc.Decrypt(s) }, "v2")
	r.changed = r.err == nil
	if !r.changed {
		r.value = v
	}
	return r
}

// vault re-seals a vault value as v2a bound to `secret:<secretID>`. A v1 value opens without
// AAD; a v2 value is refused, because sealing it as vault data would launder a value pasted in
// from another column.
func (rs resealer) vault(v, secretID string) result {
	kid, format := encryption.KidOf(v)
	r := result{value: v}
	if format == "" {
		return r
	}
	if kid != "" && kid != rs.active {
		r.kids = []string{kid}
	}
	if !rs.stale(kid, format, true) {
		return r
	}
	if format == "v2" {
		r.err = errPlainValueInVault
		return r
	}
	if secretID == "" {
		r.err = errMissingAAD
		return r
	}
	if r.err = rs.known(kid); r.err != nil {
		return r
	}
	aad := "secret:" + secretID
	opened, err := rs.enc.DecryptWithAAD(v, aad)
	if err != nil {
		r.err = err
		return r
	}
	r.value, r.err = rs.seal(opened, func(p string) (string, error) { return rs.enc.EncryptWithAAD(p, aad) },
		func(s string) (string, error) { return rs.enc.DecryptWithAAD(s, aad) }, "v2a")
	r.changed = r.err == nil
	if !r.changed {
		r.value = v
	}
	return r
}

// known refuses a ring value whose kid this node's ring lacks before Decrypt sees it, because
// Decrypt would reload the ring once per such cell; the run reloads once at its start instead.
func (rs resealer) known(kid string) error {
	if kid != "" && !rs.enc.KnowsKid(kid) {
		return encryption.ErrUnknownKid
	}
	return nil
}

// seal encrypts opened and proves the result opens back to it under a data key, before any
// write; a plaintext that is itself sealed is refused, since Encrypt would pass it through.
func (rs resealer) seal(opened string, encrypt, decrypt func(string) (string, error), format string) (string, error) {
	if encryption.IsEncrypted(opened) {
		return "", errNested
	}
	out, err := encrypt(opened)
	if err != nil {
		return "", err
	}
	if kid, f := encryption.KidOf(out); kid == "" || f != format {
		return "", errNotRingSealed
	}
	back, err := decrypt(out)
	if err != nil || back != opened {
		return "", errRoundTrip
	}
	return out, nil
}

// v1WrapPrefix is identity provider config's historical wrapper around a v1 value.
const v1WrapPrefix = "enc:v1:"

// jsonMap re-seals every sealed string value of a JSON object. Values come back bare, so an
// identity v1 value loses its wrapper. Changed values are kept even when another key fails.
func (rs resealer) jsonMap(v string, v1Wrapped bool) result {
	r := result{value: v}
	if !strings.Contains(v, "enc:") {
		return r
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(v), &m); err != nil || m == nil {
		r.err = errNotJSONMap
		return r
	}
	changed := false
	// bounded by the keys of one stored config object
	for key, raw := range m {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			continue
		}
		inner := s
		if v1Wrapped {
			if t := strings.TrimPrefix(s, v1WrapPrefix); t != s && encryption.IsEncrypted(t) {
				inner = t
			}
		}
		one := rs.plain(inner)
		r.kids = append(r.kids, one.kids...)
		if one.err != nil {
			if r.err == nil {
				r.err = one.err
			}
			continue
		}
		if !one.changed {
			continue
		}
		enc, err := json.Marshal(one.value)
		if err != nil {
			if r.err == nil {
				r.err = err
			}
			continue
		}
		m[key] = enc
		changed = true
	}
	if !changed {
		return r
	}
	out, err := json.Marshal(m)
	if err != nil {
		if r.err == nil {
			r.err = err
		}
		return r
	}
	r.value, r.changed = string(out), true
	return r
}

// pluginCell re-seals a plugin cell only when its whole trimmed value is one sealed value;
// a sealed value inside a larger cell (JSON, a list) is only counted as unconverted.
func (rs resealer) pluginCell(v string) result {
	t := strings.TrimSpace(v)
	if strings.HasPrefix(t, "enc:") && !strings.ContainsAny(t, " \t\r\n\"") {
		if _, format := encryption.KidOf(t); format != "" {
			r := rs.plain(t)
			if !r.changed {
				r.value = v
			}
			return r
		}
	}
	return result{value: v, unconverted: rs.embeddedStale(v)}
}

// embeddedStale reports whether text carries a sealed value, not at its start, that is not
// under the active key.
func (rs resealer) embeddedStale(text string) bool {
	rest := text
	for {
		i := strings.Index(rest, "enc:v")
		if i < 0 {
			return false
		}
		kid, format := encryption.KidOf(rest[i:])
		if format != "" && (format == "v1" || kid != rs.active) {
			return true
		}
		rest = rest[i+len("enc:v"):]
	}
}

// pluginJSON re-seals the sealed strings a plugin declared at paths inside a JSON cell and keeps
// the rest of the cell byte for byte where it can. A whole-cell sealed value is handled as a plain
// plugin cell; a stale value left at an undeclared path is counted as unconverted.
func (rs resealer) pluginJSON(v string, paths [][]string) result {
	t := strings.TrimSpace(v)
	if strings.HasPrefix(t, "enc:") && !strings.ContainsAny(t, " \t\r\n\"") {
		return rs.pluginCell(v)
	}
	r := result{value: v}
	if !strings.Contains(v, "enc:") {
		return r
	}
	doc, err := decodeJSON(v)
	if err != nil {
		r.err = errNotJSON
		return r
	}
	moved := map[string]string{}
	seen := map[string]bool{}
	reseal := func(s string) (string, bool) {
		if nv, ok := moved[s]; ok {
			return nv, true
		}
		if seen[s] {
			return s, false
		}
		seen[s] = true
		if _, format := encryption.KidOf(s); format == "" {
			return s, false
		}
		one := rs.plain(s)
		r.kids = append(r.kids, one.kids...)
		if one.err != nil {
			if r.err == nil {
				r.err = one.err
			}
			return s, false
		}
		if !one.changed {
			return s, false
		}
		moved[s] = one.value
		return one.value, true
	}
	// bounded by the declared paths of one column, at most plugincaps.MaxJSONPathsPerColumn
	for _, p := range paths {
		doc = rewriteJSONPath(doc, p, reseal)
	}
	if len(moved) > 0 {
		out, err := splice(v, moved, doc)
		if err != nil {
			if r.err == nil {
				r.err = err
			}
			return r
		}
		r.value, r.changed = out, true
	}
	r.unconverted = r.err == nil && rs.embeddedStale(r.value)
	return r
}

// decodeJSON reads one JSON document with numbers kept as their text, so a rewrite never turns
// a large integer into a float.
func decodeJSON(v string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(v))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errNotJSON
	}
	return doc, nil
}

// rewriteJSONPath applies fn to every string at path under node. A member segment matches that
// object member, the wildcard matches every member of an object or every element of an array.
func rewriteJSONPath(node any, path []string, fn func(string) (string, bool)) any {
	if len(path) == 0 {
		if s, ok := node.(string); ok {
			if nv, changed := fn(s); changed {
				return nv
			}
		}
		return node
	}
	seg, rest := path[0], path[1:]
	switch n := node.(type) {
	case map[string]any:
		if seg == plugincaps.JSONPathWildcard {
			for k, child := range n {
				n[k] = rewriteJSONPath(child, rest, fn)
			}
		} else if child, ok := n[seg]; ok {
			n[seg] = rewriteJSONPath(child, rest, fn)
		}
	case []any:
		if seg == plugincaps.JSONPathWildcard {
			for i, child := range n {
				n[i] = rewriteJSONPath(child, rest, fn)
			}
		}
	}
	return node
}

// splice swaps each moved value's JSON string literal in the original text, which keeps key
// order, spacing and every other value as written. When the result does not decode to the
// rewritten document (a writer escaped a character differently), the document is re-encoded.
func splice(orig string, moved map[string]string, want any) (string, error) {
	out := orig
	for old, nv := range moved {
		oldLit, err := json.Marshal(old)
		if err != nil {
			return "", err
		}
		newLit, err := json.Marshal(nv)
		if err != nil {
			return "", err
		}
		out = strings.ReplaceAll(out, string(oldLit), string(newLit))
	}
	if got, err := decodeJSON(out); err == nil && reflect.DeepEqual(got, want) {
		return out, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(want); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
