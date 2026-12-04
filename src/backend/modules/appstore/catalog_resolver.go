// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"context"
	"database/sql"

	"github.com/therealmcsparrow/mcharbor/modules/appstore/plugins"
)

// NewCatalogResolver returns a CatalogResolver backed by the enabled
// settings_catalogs rows of the requested kind, read the way the plugin store reads them.
func NewCatalogResolver(db *sql.DB) CatalogResolver {
	return catalogResolverFunc(func(ctx context.Context, kind string) ([]CatalogSource, error) {
		rows, err := plugins.EnabledCatalogSources(ctx, db, kind)
		if err != nil {
			return nil, err
		}
		out := make([]CatalogSource, 0, len(rows))
		for _, row := range rows {
			out = append(out, CatalogSource{Name: row.Name, URL: row.URL, ReadOnly: row.ReadOnly})
		}
		return out, nil
	})
}

type catalogResolverFunc func(ctx context.Context, kind string) ([]CatalogSource, error)

func (f catalogResolverFunc) EnabledAppSources(ctx context.Context, kind string) ([]CatalogSource, error) {
	return f(ctx, kind)
}
