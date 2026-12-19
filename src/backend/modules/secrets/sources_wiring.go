// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// newSourcesHandler builds the source store and fetcher and registers the fetcher as the vault's
// external caller, so every Service resolves and approves `${secret:ext://...}` through it. A
// second mount in the same process keeps the first registration, which deploys already use.
func newSourcesHandler(app *router.AppDeps, h *Handler) *sourcesHandler {
	store := NewSourceStore(app.DB, h.service)
	deps := FetcherDeps{Store: store, Vault: h.service, Prints: h.service, Decl: plugincaps.Default.SecretSource, Logger: app.Logger}
	if app.Encryption != nil {
		deps.Seal = app.Encryption
	}
	if app.RBACService != nil {
		deps.Authz = app.RBACService.DenyAware()
	}
	if app.PluginRoutes != nil {
		deps.Plugins = app.PluginRoutes
	}
	if app.AuditLog != nil {
		deps.Audit = app.AuditLog
	}
	fetcher := NewSourceFetcher(deps)
	if err := coresecrets.ExternalSources.Register(fetcher); err != nil && !errors.Is(err, coresecrets.ErrCallerRegistered) {
		app.Logger.Error("secrets: registering the external source caller failed", "error", err)
	}
	return &sourcesHandler{h: h, store: store, fetcher: fetcher, decl: deps.Decl}
}
