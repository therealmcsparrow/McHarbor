// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	coreinstancebackup "github.com/therealmcsparrow/mcharbor/core/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/pluginruntime"
	modAppstore "github.com/therealmcsparrow/mcharbor/modules/appstore"
	pluginspkg "github.com/therealmcsparrow/mcharbor/modules/appstore/plugins"
	modInstanceBackup "github.com/therealmcsparrow/mcharbor/modules/instancebackup"
	storagelocations "github.com/therealmcsparrow/mcharbor/modules/storage_locations"
)

// init registers the instance-restore wiring. A restore calls back into this process:
// it restarts it, reconciles the plugin store to the recorded plugins and records an
// audited intent the forwarder flushes before anything is replaced.
func init() {
	module.Register(module.New("wiring.instance_restore", func(r module.Registrar) error {
		module.Require(r, platformKey)
		module.Require(r, modAppstore.PluginStoreKey)
		module.Provide(r, modInstanceBackup.RestoreHooksKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			p := module.Need(s, platformKey, &err)
			store := module.Need(s, modAppstore.PluginStoreKey, &err)
			if err != nil {
				return err
			}
			return module.Set(s, modInstanceBackup.RestoreHooksKey, p.restoreHooks(store))
		})
		return nil
	}))
}

// restoreHooks is what an instance restore calls back into.
func (p *platform) restoreHooks(store *pluginspkg.Handler) modInstanceBackup.RestoreHooks {
	return modInstanceBackup.RestoreHooks{
		Restart: func(ctx context.Context) error {
			_, err := p.restartSvc.RestartSelf(ctx)
			return err
		},
		Plugins: restorePluginReconciler{h: store},
		Emit: func(ctx context.Context, in coreinstancebackup.Intent) error {
			details, err := json.Marshal(in)
			if err != nil {
				return err
			}
			if err := p.auditLog.RecordContext(ctx, "", in.Actor, audit.Entry{
				Action: "instance.restore.intent", EntityType: "instance_backup", EntityID: in.ID,
				Details: string(details), Severity: "warning",
			}); err != nil {
				return err
			}
			p.auditLogForwarder.Flush(ctx)
			return nil
		},
		KeyPinned:    p.cfg.EncryptionKey != "",
		SecretPinned: p.secretPinned,
	}
}

// probeRestoreMarker opens the database with the configuration and key still
// on disk, which are the pre-restore ones until the restore is rolled forward.
func probeRestoreMarker(id string) (bool, error) {
	cfg, err := config.Load()
	if err != nil {
		return false, err
	}
	enc, err := encryption.New(cfg.DataDir, cfg.EncryptionKey)
	if err != nil {
		return false, err
	}
	dbCfg, _, err := dbconfig.Resolve(cfg, enc, demoBootDatabase)
	if err != nil {
		return false, err
	}
	database, err := db.Open(dbCfg)
	if err != nil {
		return false, err
	}
	defer func() {
		if err := database.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "closing the restore probe connection: %v\n", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return coreinstancebackup.HasMarker(ctx, database, dbCfg.Driver, id)
}

// restorePluginReconciler adapts the plugin store to the instance restore,
// which records plugins by slug, version and enabled flag.
type restorePluginReconciler struct{ h *pluginspkg.Handler }

// ReconcileInstalled implements modInstanceBackup.PluginReconciler.
func (r restorePluginReconciler) ReconcileInstalled(ctx context.Context, want []coreinstancebackup.PluginRecord) []modInstanceBackup.PluginOutcome {
	targets := make([]pluginspkg.PluginTarget, 0, len(want))
	for _, p := range want {
		targets = append(targets, pluginspkg.PluginTarget{Slug: p.Slug, Version: p.Version, Enabled: p.Enabled, AllowUnsigned: true})
	}
	var out []modInstanceBackup.PluginOutcome
	for _, o := range r.h.ReconcileInstalled(ctx, targets) {
		out = append(out, modInstanceBackup.PluginOutcome{Slug: o.Slug, Version: o.Version, Action: o.Action, Error: o.Error})
	}
	return out
}

// instanceBackupStorage sends instance exports to a storage location through
// the same streaming bridge plugins use. The export is already encrypted, so
// the bridge does not wrap it again.
type instanceBackupStorage struct{ bridge *storagelocations.HostBridge }

// Upload implements modInstanceBackup.Uploader.
func (s instanceBackupStorage) Upload(ctx context.Context, locationID, key string, body io.Reader, size int64) (string, error) {
	res, err := s.bridge.UploadStream(ctx, "instance-backup", pluginruntime.StorageStreamDispatch{
		LocationID: locationID, Key: key, Body: body, SizeHint: size,
	})
	if err != nil {
		return "", err
	}
	return res.RemotePath, nil
}

// Delete implements modInstanceBackup.Uploader.
func (s instanceBackupStorage) Delete(ctx context.Context, locationID, key string) error {
	return s.bridge.DeleteObject(ctx, "instance-backup", locationID, key)
}
