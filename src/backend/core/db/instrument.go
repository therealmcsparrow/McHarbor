// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
)

// ConnectorWrapper decorates the connector a backend is opened through, so
// instrumentation can observe every statement without this package importing it.
type ConnectorWrapper func(c driver.Connector, backend Driver) driver.Connector

// openDriver is sql.Open with wrap (Config.Wrap) applied. The wrapper is a stdlib-only seam
// because this package is linked into plugins, and a dependency added to it would change
// their ABI on every edit to that dependency.
func openDriver(driverName, dsn string, backend Driver, wrap ConnectorWrapper) (*sql.DB, error) {
	plain, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, err
	}
	if wrap == nil {
		return plain, nil
	}
	drv := plain.Driver()
	if err := plain.Close(); err != nil {
		return nil, fmt.Errorf("closing unwrapped %s handle: %w", driverName, err)
	}

	var connector driver.Connector
	if dc, ok := drv.(driver.DriverContext); ok {
		connector, err = dc.OpenConnector(dsn)
		if err != nil {
			return nil, err
		}
	} else {
		connector = dsnConnector{drv: drv, dsn: dsn}
	}
	return sql.OpenDB(wrap(connector, backend)), nil
}

type dsnConnector struct {
	drv driver.Driver
	dsn string
}

// Connect implements driver.Connector.
func (c dsnConnector) Connect(context.Context) (driver.Conn, error) { return c.drv.Open(c.dsn) }

// Driver implements driver.Connector.
func (c dsnConnector) Driver() driver.Driver { return c.drv }
