// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers terminal module routes; sealed is the sealed-secrets port, nil without the secrets module.
func Mount(app *router.AppDeps, sealed sealedsecrets.Port) {
	h := NewHandler(app)
	h.sealed = sealed

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/terminal", func(r *apispec.Router) {
			r.Get("/ws", h.HandleWS, apispec.WebSocket(), apispec.Scoped(), apispec.Query("container", ""), apispec.Query("shell", ""), apispec.Query("user", ""), apispec.Query("workDir", ""), apispec.Query("root", "On a container that mounts a sealed secret volume, open the shell as root (or as user); needs secrets.mount.view and a step-up window, audited as secret_mount_root_shell. Without it such a shell runs as 65534:65534."), apispec.Query("debugSession", "Attach to a debug shell installed by POST /containers/{id}/debug-shell; needs containers.debug_shell."))
		})
	})
}
