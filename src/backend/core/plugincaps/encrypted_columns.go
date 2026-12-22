// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// EncryptedColumn is one column of an encrypted-columns table. With no JSONPaths the whole
// cell is one sealed value; with them the cell is JSON and each path names sealed strings in it.
type EncryptedColumn struct {
	Name      string   `yaml:"name" json:"name"`
	JSONPaths []string `yaml:"json_paths,omitempty" json:"jsonPaths,omitempty"`
}

// Limits of one encrypted-columns declaration. They keep the sweep's work per row bounded and
// make an accidental wildcard-everything declaration a refusal rather than a slow sweep.
const (
	MaxEncryptedKeys      = 4
	MaxEncryptedColumns   = 16
	MaxJSONPathsPerColumn = 32
	MaxJSONPathDepth      = 8
)

// JSONPathWildcard is the path segment that matches every element of an array or every member
// of an object.
const JSONPathWildcard = "*"

var (
	// reSQLIdent is the identifier shape a declaration may name. It is narrower than what
	// QuoteIdent can quote, so a declared name never needs quoting to mean what it says.
	reSQLIdent = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	// reJSONSegment is one object member name in a JSON path.
	reJSONSegment = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// pluginTablePrefix is the prefix the plugin's own tables carry: a declared table_prefix, or
// plugin_<slug with hyphens as underscores>_, the same rule the loader's database handle applies.
func pluginTablePrefix(doc *manifestDoc) string {
	if doc.TablePrefix != "" {
		return doc.TablePrefix
	}
	return "plugin_" + strings.ReplaceAll(doc.Slug, "-", "_") + "_"
}

// validateEncryptedColumns holds a declaration to one of the plugin's own tables, to plain SQL
// identifiers, and to well-formed JSON paths, so the key ring never sweeps a host table on a
// plugin's word and never builds a query from a name it would have to quote.
func validateEncryptedColumns(doc *manifestDoc, c Capability) error {
	prefix := pluginTablePrefix(doc)
	if !strings.HasPrefix(prefix, "plugin_") {
		return fmt.Errorf("table_prefix %q must start with plugin_", prefix)
	}
	if !reSQLIdent.MatchString(c.Table) {
		return fmt.Errorf("table %q must match %s", c.Table, reSQLIdent)
	}
	if !strings.HasPrefix(c.Table, prefix) || len(c.Table) == len(prefix) {
		return fmt.Errorf("table %q is not one of this plugin's tables (%s*)", c.Table, prefix)
	}
	if len(c.Keys) > MaxEncryptedKeys {
		return fmt.Errorf("keys: at most %d columns", MaxEncryptedKeys)
	}
	for i, k := range c.Keys {
		if !reSQLIdent.MatchString(k) {
			return fmt.Errorf("keys: %q must match %s", k, reSQLIdent)
		}
		if slices.Contains(c.Keys[:i], k) {
			return fmt.Errorf("keys: %q is listed twice", k)
		}
	}
	if len(c.Columns) > MaxEncryptedColumns {
		return fmt.Errorf("columns: at most %d columns", MaxEncryptedColumns)
	}
	seen := map[string]bool{}
	for i, col := range c.Columns {
		if !reSQLIdent.MatchString(col.Name) {
			return fmt.Errorf("columns[%d].name %q must match %s", i, col.Name, reSQLIdent)
		}
		if seen[col.Name] {
			return fmt.Errorf("columns: %q is listed twice", col.Name)
		}
		seen[col.Name] = true
		if slices.Contains(c.Keys, col.Name) {
			return fmt.Errorf("columns: %q is a key column", col.Name)
		}
		if err := validateJSONPaths(col.JSONPaths); err != nil {
			return fmt.Errorf("columns[%d].json_paths: %w", i, err)
		}
	}
	return nil
}

// validateJSONPaths checks each path is dot-separated member names or wildcards, bounded in
// depth and count, with no repeats.
func validateJSONPaths(paths []string) error {
	if len(paths) > MaxJSONPathsPerColumn {
		return fmt.Errorf("at most %d paths", MaxJSONPathsPerColumn)
	}
	for i, p := range paths {
		if _, err := ParseJSONPath(p); err != nil {
			return err
		}
		if slices.Contains(paths[:i], p) {
			return fmt.Errorf("%q is listed twice", p)
		}
	}
	return nil
}

// errJSONPath is the shape every malformed path is refused with.
var errJSONPath = errors.New("must be dot-separated member names (A-Z a-z 0-9 _ -) or *")

// ParseJSONPath splits a declared path into its segments. It is the one parser the validator
// and the key ring share, so a path that validates is a path the sweep walks the same way.
func ParseJSONPath(p string) ([]string, error) {
	if p == "" {
		return nil, fmt.Errorf("path %q %w", p, errJSONPath)
	}
	segs := strings.Split(p, ".")
	if len(segs) > MaxJSONPathDepth {
		return nil, fmt.Errorf("path %q is deeper than %d segments", p, MaxJSONPathDepth)
	}
	for _, s := range segs {
		if s != JSONPathWildcard && !reJSONSegment.MatchString(s) {
			return nil, fmt.Errorf("path %q %w", p, errJSONPath)
		}
	}
	return segs, nil
}

// EncryptedColumns returns every loaded plugin's encrypted-columns declarations, in All's order.
func (r *Registry) EncryptedColumns() []Capability {
	return r.OfKind(KindEncryptedColumns)
}
