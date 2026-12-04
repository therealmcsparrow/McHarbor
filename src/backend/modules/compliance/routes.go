// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compliance

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	hac "github.com/therealmcsparrow/mcharbor/core/contracts/ha"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the read-only posture endpoint behind compliance.view. The export
// flag only changes the redaction default and records an audit entry. cluster and
// ha may be nil; the HA section then reports an unknown cluster state.
func Mount(app *router.AppDeps, cluster clusterc.Provider, ha hac.Mode) {
	svc := NewService(app.DB, Sources{
		Config:           app.Config,
		BackupKeySet:     func() bool { return app.BackupCrypto != nil },
		BackupKeyID:      func() string { return backupKeyID(app) },
		HA:               func(ctx context.Context) HAState { return haState(ctx, cluster, ha) },
		SharedDBCheck:    func() bool { return db.DriverOf() != db.DriverSQLite },
		SelfEnvironments: SelfEnvironmentsFrom(app.DB, app.DockerPool),
	}, app.Logger)
	h := &handler{app: app, svc: svc}
	view := rbac.RequirePermission(app.RBACService, rbac.PermComplianceView)
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.With(view).Get("/compliance/posture", h.handlePosture,
			apispec.Query("sections", "Comma-separated section IDs; empty means all"),
			apispec.Query("redact", "1 blanks sensitive facts; defaults to 1 when export=1"),
			apispec.Query("export", "1 records the download in the audit log"),
			apispec.Response(Report{}))
	})
}

func backupKeyID(app *router.AppDeps) string {
	if app.BackupCrypto == nil {
		return ""
	}
	return app.BackupCrypto.KeyID()
}

// haState reads the cluster service at request time, so readiness and membership are
// current for each report rather than as they stood at mount.
func haState(ctx context.Context, cluster clusterc.Provider, ha hac.Mode) HAState {
	st := HAState{Driver: string(db.DriverOf()), PluginStore: pluginStoreKind(os.Getenv("MCHARBOR_PLUGIN_STORE"))}
	if ha != nil {
		st.Mode = ha.Mode()
	}
	if cluster == nil {
		return st
	}
	cs := cluster.Info()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	st.Known = true
	st.Ready, _ = cs.Ready(ctx)
	if reg := cs.Membership(); reg != nil {
		st.NodeID, st.Role = reg.NodeID(), reg.Role()
	}
	return st
}

// pluginStoreKind reduces MCHARBOR_PLUGIN_STORE to its kind, dropping the path or
// storage-location ID a shared-fs or object store carries.
func pluginStoreKind(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "local"
	}
	if i := strings.IndexByte(v, ':'); i >= 0 {
		return v[:i]
	}
	return v
}
