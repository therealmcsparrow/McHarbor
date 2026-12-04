// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql/driver"
	"errors"
	"sync/atomic"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/sqldialect"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
	"github.com/therealmcsparrow/mcharbor/modules/settings"
	"github.com/therealmcsparrow/mcharbor/modules/system"
)

// selfExitFunc is how this process ends itself for a native restart: it marks the restart,
// so the deferred exit uses SelfRestartExitCode, and wakes main's shutdown select.
func selfExitFunc(selfRestart *atomic.Bool, restartRequested chan<- struct{}) func() {
	return func() {
		selfRestart.Store(true)
		select {
		case restartRequested <- struct{}{}:
		default:
		}
	}
}

// settingsNativeHost is the native layout the settings module keeps backup keys in and puts
// them into service with a self-restart; nil inside a container, where a recreate does it.
func settingsNativeHost(dataDir string, restartSvc *system.Service) *settings.NativeHost {
	if !system.RunningNatively() {
		return nil
	}
	return &settings.NativeHost{DataDir: dataDir, Restart: func(ctx context.Context) error {
		_, restartErr := restartSvc.RestartSelf(ctx)
		if errors.Is(restartErr, system.ErrRestartNotSupervised) {
			return settings.ErrNativeRestartUnsupervised
		}
		return restartErr
	}}
}

// instrumentedConnector is the database's connector wrapper: query telemetry on every
// backend, plus the SQL dialect rewrite the network backends need.
func instrumentedConnector(c driver.Connector, backend db.Driver) driver.Connector {
	switch backend {
	case db.DriverPostgres:
		return telemetry.WrapDBConnectorWithDialect(c, string(backend), telemetry.Dialect{
			Rewrite: sqldialect.Postgres, Args: sqldialect.PostgresArgs, Value: sqldialect.PostgresValue})
	case db.DriverMySQL:
		return telemetry.WrapDBConnectorWithDialect(c, string(backend), telemetry.Dialect{
			Rewrite: sqldialect.MySQL, Args: sqldialect.MySQLArgs, Retry: sqldialect.MySQLRetry})
	case db.DriverMSSQL:
		// No time-column registry, unlike MySQL: every timestamp column in the
		// schema is TEXT, so an RFC3339 argument has no DATETIME target to be
		// reshaped for and must reach the column byte for byte.
		return telemetry.WrapDBConnectorWithDialect(c, string(backend), telemetry.Dialect{
			Rewrite: sqldialect.MSSQL, Args: sqldialect.MSSQLArgs, Value: sqldialect.MSSQLValue})
	}
	return telemetry.WrapDBConnector(c, string(backend))
}
