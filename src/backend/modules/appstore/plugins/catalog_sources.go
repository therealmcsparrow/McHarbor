// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// CatalogSourceRow is one enabled settings_catalogs row. The app store, the plugin
// store and the plugin catalog handle all resolve from the same rows.
type CatalogSourceRow struct {
	Name string
	URL  string
	// ReadOnly marks a built-in row. Only the app store consumes it, to
	// decide whether a source may be fetched over the network; the
	// plugin store gates remote reads on the scheme alone because a
	// plugin entry is an indirection the installer re-checks, not a
	// payload the host executes as-is.
	ReadOnly bool
}

// EnabledCatalogSources reads the enabled settings_catalogs rows of kind, built-in
// rows first, then by name. A nil db (unit tests) has no sources.
func EnabledCatalogSources(ctx context.Context, db *sql.DB, kind string) ([]CatalogSourceRow, error) {
	if db == nil {
		return nil, nil
	}

	rows, err := db.QueryContext(ctx, `
		SELECT name, url, readonly
		FROM settings_catalogs
		WHERE kind = ? AND enabled = 1
		ORDER BY readonly DESC, name ASC
		LIMIT 1000
	`, kind)
	if err != nil {
		return nil, fmt.Errorf("querying enabled %s catalogs: %w", kind, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()

	out := make([]CatalogSourceRow, 0, 4)
	for rows.Next() {
		var row CatalogSourceRow
		if err := rows.Scan(&row.Name, &row.URL, &row.ReadOnly); err != nil {
			return nil, fmt.Errorf("scanning enabled %s catalog: %w", kind, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating enabled %s catalogs: %w", kind, err)
	}
	return out, nil
}

// NewCatalogResolver returns a CatalogResolver backed by the settings_catalogs
// table, so the official GitHub catalog appears first and user-added catalogs
// follow, without this package importing the catalogs module.
func NewCatalogResolver(db *sql.DB) CatalogResolver {
	return catalogResolverFunc(func(ctx context.Context, kind string) ([]PluginSource, error) {
		rows, err := EnabledCatalogSources(ctx, db, kind)
		if err != nil {
			return nil, err
		}
		out := make([]PluginSource, 0, len(rows))
		for _, row := range rows {
			out = append(out, PluginSource{Name: row.Name, URL: row.URL})
		}
		return out, nil
	})
}

// catalogResolverFunc adapts a closure to CatalogResolver.
type catalogResolverFunc func(ctx context.Context, kind string) ([]PluginSource, error)

// EnabledPluginSources is the single method on CatalogResolver.
func (f catalogResolverFunc) EnabledPluginSources(ctx context.Context, kind string) ([]PluginSource, error) {
	return f(ctx, kind)
}

// NewCatalogHandle returns the plugin.CatalogHandle the runtime hands to plugins
// that declare `catalog.source.register`. It reads the same enabled rows the app
// and plugin stores resolve from, so a contributed category behaves like the two
// that were always there.
func NewCatalogHandle(db *sql.DB) plugin.CatalogHandle {
	return catalogHandle{db: db}
}

type catalogHandle struct {
	db *sql.DB
}

func (h catalogHandle) Available() bool { return h.db != nil }

func (h catalogHandle) Sources(ctx context.Context, kind string) ([]plugin.CatalogSourceRef, error) {
	rows, err := EnabledCatalogSources(ctx, h.db, kind)
	if err != nil {
		return nil, err
	}
	out := make([]plugin.CatalogSourceRef, 0, len(rows))
	for _, row := range rows {
		out = append(out, plugin.CatalogSourceRef{Name: row.Name, URL: row.URL, ReadOnly: row.ReadOnly})
	}
	return out, nil
}
