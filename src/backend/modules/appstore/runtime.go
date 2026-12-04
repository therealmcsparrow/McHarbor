// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"database/sql"
	"log/slog"

	scanc "github.com/therealmcsparrow/mcharbor/core/contracts/scan"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// StackRemovalProgress reports stack cleanup progress.
type StackRemovalProgress = stacksc.AppRemovalProgress

// StackInstallInput captures the stack payload needed for an app installation.
type StackInstallInput = stacksc.AppInstallInput

// StackInstallOutput describes the created stack.
type StackInstallOutput = stacksc.AppInstallOutput

// InstallScannerResult summarizes a completed vulnerability scan.
type InstallScannerResult = scanc.InstallScanResult

// StackInstaller creates managed stacks for app installs.
type StackInstaller = stacksc.AppInstaller

// InstallScanner runs the optional scan-on-install flow.
type InstallScanner = scanc.InstallScanner

// StackService is what NewServiceWithStacks takes: installs and removals, plus which
// stacks an environment actually has, for the installed-flag reconciliation.
type StackService interface {
	StackInstaller
	StackPresenceChecker
}

// NewServiceWithStacks builds the service over stacks and also reconciles the installed
// flag through it, so an app whose containers were removed outside the store, by hand
// from the Docker overview on a local or an agent environment alike, stops reading as installed.
// resolver, when non-nil, is the catalog resolver (SetCatalogResolver).
func NewServiceWithStacks(db *sql.DB, stacks StackService, scanner InstallScanner, logger *slog.Logger, resolver CatalogResolver) *Service {
	svc := NewService(db, stacks, scanner, logger)
	svc.SetStackPresence(stacks)
	if resolver != nil {
		svc.SetCatalogResolver(resolver)
	}
	return svc
}
