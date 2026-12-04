// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugin/host"
)

// NewStoreHandler builds the /api/appstore/plugins HTTP surface
// using the settings_catalogs-driven resolver. It composes three
// pieces:
//
//   - NewService consumes the resolver and merges entries from
//     every source (built-in GitHub + dev /mnt/plugins + any user
//     additions) by slug. *Service also satisfies plugins.Contributor
//     (compile-time asserted at installer.go:101), so the same value
//     is passed to NewInstaller as the contribution tracker — no
//     separate adapter type needed.
//   - NewInstaller is the production DefaultInstaller. It owns
//     the verify → extract → manifest → migrations → persist pipeline
//     plus the 7-step uninstall gate chain and the Configure flow.
//   - audit.NewLogger is the audit-log dependency the Handler requires.
//
// Trust keys come from host.LoadTrustedKeysFromEnv: the
// MCHARBOR_PLUGIN_TRUST_KEYS path first, then the
// $DATA_DIR/plugin-catalog/signing-key.pub fallback. The image bakes
// its public key in and points the env var at it, so first-party
// plugins verify out of the box.
//
// With no key configured the slice is empty and every install is
// recorded unsigned — allowed, warned about, and labelled, which is
// the documented policy. A key that fails to parse is different: that
// is a misconfigured host, so it is logged loudly rather than silently
// downgrading every future install to unsigned.
//
// catalogSync re-projects plugin-declared catalog sources into
// settings_catalogs. Passed as a function rather than the catalogs service so
// this package never imports the catalogs module.
func NewStoreHandler(db *sql.DB, resolver CatalogResolver, enc *encryption.Service, logger *slog.Logger, dataDir string, catalogSync func(context.Context) error, catalogPurge func(context.Context, []string) (int, error), opts ...StoreOption) *Handler {
	var o storeOptions
	for _, opt := range opts {
		opt(&o)
	}
	auditOpts := o.audit
	svc := NewService(db, resolver, "")
	trustKeys, err := host.LoadTrustedKeysFromEnv()
	if err != nil {
		logger.Error("plugin trust keys could not be loaded; installs will be recorded unsigned",
			"error", err)
		trustKeys = nil
	}
	if len(trustKeys) > 0 {
		logger.Info("plugin signature verification enabled", "trust_keys", len(trustKeys))
	}
	installer := NewInstaller(
		dataDir,
		db,
		svc,
		enc,
		audit.NewLogger(db, "", auditOpts...),
		svc, // doubles as Contributor — see var _ Contributor = (*Service)(nil)
		logger,
		trustKeys,
	).WithCatalogSync(catalogSync).WithCatalogPurge(catalogPurge)
	h := NewHandlerWithDataDir(installer, svc, audit.NewLogger(db, "", auditOpts...), dataDir)
	if o.loaded != nil {
		h.SetRuntimeLoaded(o.loaded)
	}
	if o.onChange != nil {
		h.SetOnChange(o.onChange)
	}
	return h
}

// StoreOption configures the store handler NewStoreHandler builds.
type StoreOption func(*storeOptions)

type storeOptions struct {
	audit    []audit.LoggerOption
	loaded   func() map[string]bool
	onChange func(slug string)
}

// WithAuditOptions are applied to the installer's and the handler's audit loggers.
func WithAuditOptions(opts ...audit.LoggerOption) StoreOption {
	return func(o *storeOptions) { o.audit = append(o.audit, opts...) }
}

// WithRuntimeLoaded is SetRuntimeLoaded at construction.
func WithRuntimeLoaded(fn func() map[string]bool) StoreOption {
	return func(o *storeOptions) { o.loaded = fn }
}

// WithOnChange is SetOnChange at construction; it runs synchronously after a successful
// install, uninstall, enable or disable, before the response.
func WithOnChange(fn func(slug string)) StoreOption {
	return func(o *storeOptions) { o.onChange = fn }
}
