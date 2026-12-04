// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package system

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// ModuleList is the body of GET /system/modules: the modules this process booted, in boot
// order, and the values the composition root supplied rather than a module providing them.
type ModuleList struct {
	Modules  []module.Info `json:"modules"`
	Supplied []string      `json:"supplied"`
}

// HandleModules reports the module host's plan. Discovery hides wiring in init(), so this
// is where an operator sees what is linked and why a module mounts where it does.
func (h *Handler) HandleModules(w http.ResponseWriter, r *http.Request) {
	out := ModuleList{Modules: []module.Info{}, Supplied: []string{}}
	if h.modules != nil {
		infos, supplied, err := h.modules()
		if err != nil {
			h.app.Logger.Error("describing the module host failed", "error", err)
			response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
			return
		}
		out.Modules, out.Supplied = infos, supplied
	}
	response.OK(w, out)
}
