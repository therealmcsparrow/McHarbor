// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// HostnameInput is the body of a hostname change.
type HostnameInput struct {
	Hostname string `json:"hostname"`
}

// HostnameSupport says whether an installed plugin can publish a hostname.
type HostnameSupport struct {
	Available bool `json:"available"`
}

// AttachHostnames wires the hostname provider over the live plugin router and the host-header
// gate in front of routing. The gate does nothing until a page is given a hostname.
func AttachHostnames(app *router.AppDeps, svc *Service, upstream UpstreamResolver) {
	var routes PluginRouteServer
	if app.PluginRoutes != nil {
		routes = app.PluginRoutes
	}
	svc.SetHostnameProvider(NewPluginHostnames(routes, plugincaps.Default.HostnameProviders, upstream), func(msg string, args ...any) {
		app.Logger.Warn(msg, args...)
	})
}

func (h *Handler) failHostname(w http.ResponseWriter, r *http.Request, op string, err error) {
	var pe *ProviderError
	switch {
	case errors.Is(err, ErrInvalidHostname):
		response.BadRequestCode(w, r, ErrStatusPageInvalidHostname)
	case errors.Is(err, ErrHostnameTaken):
		response.ConflictCode(w, r, ErrStatusPageHostnameTaken)
	case errors.Is(err, ErrHostnameUnavailable):
		response.ConflictCode(w, r, ErrStatusPageHostnameUnavailable)
	case errors.As(err, &pe), errors.Is(err, ErrNoUpstream):
		h.app.Logger.Warn("status pages: "+op, "error", err)
		response.BadRequestCause(w, r, ErrStatusPageHostnameFailed, err)
	default:
		h.fail(w, r, op, ErrStatusPageSaveFailed, err)
	}
}

// HandleHostnameSupport reports whether any plugin can publish a hostname.
func (h *Handler) HandleHostnameSupport(w http.ResponseWriter, _ *http.Request) {
	response.OK(w, HostnameSupport{Available: h.service.HostnameSupported()})
}

// HandleHostnameGet re-reads the provisioning state of a page's hostname.
func (h *Handler) HandleHostnameGet(w http.ResponseWriter, r *http.Request) {
	p, err := h.service.RefreshHostname(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.failHostname(w, r, "reading a hostname", err)
		return
	}
	response.OK(w, p)
}

// HandleHostnameSet binds a hostname to a page.
func (h *Handler) HandleHostnameSet(w http.ResponseWriter, r *http.Request) {
	var in HostnameInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	p, err := h.service.SetHostname(r.Context(), chi.URLParam(r, "id"), in.Hostname)
	if err != nil {
		h.failHostname(w, r, "setting a hostname", err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "status_page.hostname_set", Severity: "warning", EntityType: "status_page",
		EntityID: p.ID, EntityName: p.Slug, Details: "status page served on " + p.CustomHostname,
	})
	response.OK(w, p)
}

// HandleHostnameClear releases a page's hostname.
func (h *Handler) HandleHostnameClear(w http.ResponseWriter, r *http.Request) {
	p, err := h.service.ClearHostname(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.failHostname(w, r, "clearing a hostname", err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "status_page.hostname_clear", Severity: "warning", EntityType: "status_page",
		EntityID: p.ID, EntityName: p.Slug, Details: "status page hostname released",
	})
	response.OK(w, p)
}
