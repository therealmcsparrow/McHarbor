// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// pluginEncryptedColumn mirrors the host's plugincaps.EncryptedColumn.
type pluginEncryptedColumn struct {
	Name      string   `yaml:"name"`
	JSONPaths []string `yaml:"json_paths"`
}

// The limits mirror the host's plugincaps.MaxEncrypted* constants.
const (
	pluginMaxEncryptedKeys      = 4
	pluginMaxEncryptedColumns   = 16
	pluginMaxJSONPathsPerColumn = 32
	pluginMaxJSONPathDepth      = 8
)

var (
	rePluginSQLIdent    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	rePluginJSONSegment = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// validateCapEncryptedColumns mirrors the host's plugincaps.validateEncryptedColumns.
func validateCapEncryptedColumns(m pluginManifest, c pluginCapDecl) error {
	prefix := m.TablePrefix
	if prefix == "" {
		prefix = "plugin_" + strings.ReplaceAll(m.Slug, "-", "_") + "_"
	}
	if !strings.HasPrefix(prefix, "plugin_") {
		return fmt.Errorf("table_prefix %q must start with plugin_", prefix)
	}
	if !rePluginSQLIdent.MatchString(c.Table) {
		return fmt.Errorf("table %q must match %s", c.Table, rePluginSQLIdent)
	}
	if !strings.HasPrefix(c.Table, prefix) || len(c.Table) == len(prefix) {
		return fmt.Errorf("table %q is not one of this plugin's tables (%s*)", c.Table, prefix)
	}
	if len(c.Keys) > pluginMaxEncryptedKeys {
		return fmt.Errorf("keys: at most %d columns", pluginMaxEncryptedKeys)
	}
	for i, k := range c.Keys {
		if !rePluginSQLIdent.MatchString(k) {
			return fmt.Errorf("keys: %q must match %s", k, rePluginSQLIdent)
		}
		if slices.Contains(c.Keys[:i], k) {
			return fmt.Errorf("keys: %q is listed twice", k)
		}
	}
	if len(c.Columns) > pluginMaxEncryptedColumns {
		return fmt.Errorf("columns: at most %d columns", pluginMaxEncryptedColumns)
	}
	seen := map[string]bool{}
	for i, col := range c.Columns {
		if !rePluginSQLIdent.MatchString(col.Name) {
			return fmt.Errorf("columns[%d].name %q must match %s", i, col.Name, rePluginSQLIdent)
		}
		if seen[col.Name] {
			return fmt.Errorf("columns: %q is listed twice", col.Name)
		}
		seen[col.Name] = true
		if slices.Contains(c.Keys, col.Name) {
			return fmt.Errorf("columns: %q is a key column", col.Name)
		}
		if err := validateCapJSONPaths(col.JSONPaths); err != nil {
			return fmt.Errorf("columns[%d].json_paths: %w", i, err)
		}
	}
	return nil
}

// validateCapJSONPaths mirrors the host's plugincaps.validateJSONPaths and ParseJSONPath.
func validateCapJSONPaths(paths []string) error {
	if len(paths) > pluginMaxJSONPathsPerColumn {
		return fmt.Errorf("at most %d paths", pluginMaxJSONPathsPerColumn)
	}
	for i, p := range paths {
		segs := strings.Split(p, ".")
		if p == "" {
			return fmt.Errorf("path %q must be dot-separated member names (A-Z a-z 0-9 _ -) or *", p)
		}
		if len(segs) > pluginMaxJSONPathDepth {
			return fmt.Errorf("path %q is deeper than %d segments", p, pluginMaxJSONPathDepth)
		}
		for _, s := range segs {
			if s != "*" && !rePluginJSONSegment.MatchString(s) {
				return fmt.Errorf("path %q must be dot-separated member names (A-Z a-z 0-9 _ -) or *", p)
			}
		}
		if slices.Contains(paths[:i], p) {
			return fmt.Errorf("%q is listed twice", p)
		}
	}
	return nil
}
