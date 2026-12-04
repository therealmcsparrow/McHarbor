// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package system

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Host is what the system module needs from the composition root.
type Host struct {
	// UpdateLeader keeps scheduled host updates and reboots on the elected node; nil runs them here.
	UpdateLeader func(context.Context) bool
	// SelfExit ends this process for a native restart: a graceful shutdown, then an exit
	// with SelfRestartExitCode.
	SelfExit func()
	// Modules describes the module host this process booted, for GET /system/modules; nil
	// answers it with an empty list.
	Modules func() ([]module.Info, []string, error)
}

// mountModulesRoute registers GET /system/modules behind system.view; the test mounts it through here so
// dropping the gate fails it.
func mountModulesRoute(r *apispec.Router, app *router.AppDeps, h *Handler) {
	r.With(rbac.RequireGlobalPermission(app.RBACService, PermSystemView)).Get("/modules", h.HandleModules, apispec.Response(ModuleList{}))
}

// Mount registers system module routes.
// host carries what only the composition root knows; both are set before the schedulers start.
func Mount(app *router.AppDeps, host Host) {
	setHostUpdateLeader(host.UpdateLeader)
	if host.SelfExit != nil {
		setSelfExit(host.SelfExit)
	}
	h := NewHandler(app)
	h.modules = host.Modules
	h.hostUpdates.StartScheduler(context.Background())
	h.reboots.StartScheduler(context.Background())

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/system", func(r *apispec.Router) {
			mountModulesRoute(r, app, h)
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermTerminalAccess)).Get("/host-terminal/ws", h.HandleOSTerminalWS, apispec.WebSocket(), apispec.Scoped())
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermLogsView)).Get("/os-logs", h.HandleOSLogs, apispec.Scoped(), apispec.Query("source", ""), apispec.Query("tail", ""), apispec.Query("target", ""))
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesView)).Get("/os-info", h.HandleHostOSInfo, apispec.Scoped())
			mountHostDeviceRoutes(r, app, &hostDevicesHandler{app: app, lister: h.svc})
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesView)).Get("/os-updates/state", h.HandleHostUpdateState, apispec.Scoped())
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesView)).Get("/os-updates/check", h.HandleHostUpdateCheck, apispec.Scoped())
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesView)).Get("/os-updates/stream", h.HandleHostUpdateStream, apispec.SSE(), apispec.Query("job", ""), apispec.Query("offset", ""))
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesManage)).Put("/os-updates/schedule", h.HandleHostUpdateSchedule, apispec.Scoped())
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesManage)).Post("/os-updates/apply", h.HandleHostUpdateApply, apispec.Scoped())
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesView)).Get("/os-reboot", h.HandleHostRebootState, apispec.Scoped(), apispec.Response(HostRebootState{}))
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesView)).Get("/os-reboot/inventory", h.HandleHostRebootInventory, apispec.Scoped(), apispec.Response(HostRebootInventory{}))
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesReboot)).Post("/os-reboot", h.HandleHostRebootSchedule, apispec.Scoped(), apispec.Request(HostRebootRequest{}), apispec.Response(HostReboot{}))
			r.With(rbac.RequirePermission(app.RBACService, PermHostUpdatesReboot)).Delete("/os-reboot", h.HandleHostRebootCancel, apispec.Scoped())
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfView)).Get("/self/os-reboot", h.HandleSelfHostRebootState, apispec.Response(HostRebootState{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfView)).Get("/self/os-reboot/inventory", h.HandleSelfHostRebootInventory, apispec.Response(HostRebootInventory{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfReboot)).Post("/self/os-reboot", h.HandleSelfHostRebootSchedule, apispec.Request(HostRebootRequest{}), apispec.Response(HostReboot{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfReboot)).Delete("/self/os-reboot", h.HandleSelfHostRebootCancel)
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfView)).Get("/self/os-info", h.HandleSelfHostOSInfo)
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfView)).Get("/self/os-updates/state", h.HandleSelfHostUpdateState)
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfView)).Get("/self/os-updates/check", h.HandleSelfHostUpdateCheck)
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfView)).Get("/self/os-updates/stream", h.HandleSelfHostUpdateStream, apispec.SSE(), apispec.Query("job", ""), apispec.Query("offset", ""))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfManage)).Put("/self/os-updates/schedule", h.HandleSelfHostUpdateSchedule, apispec.Request(HostUpdateSchedule{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermHostSelfManage)).Post("/self/os-updates/apply", h.HandleSelfHostUpdateApply, apispec.Request(OSUpdateApplyRequest{}), apispec.Response(HostUpdateJobStatus{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSystemManage)).Post("/restart", h.HandleRestart)
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSystemManage)).Post("/reset", h.HandleReset, apispec.Request(ResetRequest{}))
		})
	})
}
