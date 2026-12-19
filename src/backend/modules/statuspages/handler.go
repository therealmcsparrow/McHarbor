// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler serves the status page routes.
type Handler struct {
	app     *router.AppDeps
	service *Service
}

// NewHandler returns a Handler over service. narrow deps: the service is built in
// Mount with the health and incident sources main.go passes in.
func NewHandler(app *router.AppDeps, service *Service) *Handler {
	return &Handler{app: app, service: service}
}

func username(r *http.Request) string {
	if u := auth.UserFromContext(r.Context()); u != nil {
		return u.Username
	}
	return ""
}

func userID(r *http.Request) string {
	if u := auth.UserFromContext(r.Context()); u != nil {
		return u.ID
	}
	return ""
}

// auditPublishChange records a publish or withdrawal at the severity the dedicated route uses.
func (h *Handler) auditPublishChange(r *http.Request, p *Page) {
	action, details := "status_page.unpublish", "status page withdrawn from the public"
	if p.Published {
		action, details = "status_page.publish", "status page made public"
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: action, Severity: "warning", EntityType: "status_page",
		EntityID: p.ID, EntityName: p.Slug, Details: details,
	})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, op string, fallback i18n.MsgCode, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFoundCode(w, r, ErrStatusPageNotFound)
	case errors.Is(err, ErrSlugTaken):
		response.ConflictCode(w, r, ErrStatusPageSlugTaken)
	case errors.Is(err, ErrInvalidSlug):
		response.BadRequestCode(w, r, ErrStatusPageInvalidSlug)
	case errors.Is(err, ErrInvalidTitle):
		response.BadRequestCode(w, r, ErrStatusPageInvalidTitle)
	case errors.Is(err, ErrInvalidDescription):
		response.BadRequestCode(w, r, ErrStatusPageInvalidDescription)
	case errors.Is(err, ErrTooManyItems):
		response.BadRequestCode(w, r, ErrStatusPageTooManyItems)
	case errors.Is(err, ErrInvalidItem):
		response.BadRequestCode(w, r, ErrStatusPageInvalidItem)
	case errors.Is(err, ErrEnvironmentForbidden):
		response.ForbiddenCode(w, r, ErrStatusPageEnvironmentForbidden)
	case errors.Is(err, ErrUnknownEnvironment):
		response.BadRequestCode(w, r, ErrStatusPageUnknownEnvironment)
	default:
		h.app.Logger.Error("status pages: "+op, "error", err)
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// HandleList returns every page.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	pages, err := h.service.List(r.Context(), userID(r))
	if err != nil {
		h.fail(w, r, "listing pages", ErrStatusPageLoadFailed, err)
		return
	}
	response.OK(w, pages)
}

// HandleSources lists the plugin item kinds the caller may pick in ?env=, with the label each plugin declared.
func (h *Handler) HandleSources(w http.ResponseWriter, r *http.Request) {
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrStatusPageUnknownEnvironment)
		return
	}
	out, err := h.service.Sources(r.Context(), userID(r), envID)
	if err != nil {
		h.fail(w, r, "listing source kinds", ErrStatusPageLoadFailed, err)
		return
	}
	response.OK(w, out)
}

// HandleSourceSubjects lists the services of one plugin kind in ?env= for the editor's picker.
func (h *Handler) HandleSourceSubjects(w http.ResponseWriter, r *http.Request) {
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrStatusPageUnknownEnvironment)
		return
	}
	out, err := h.service.SourceSubjects(r.Context(), userID(r), envID, chi.URLParam(r, "kind"))
	if err != nil {
		h.fail(w, r, "listing source subjects", ErrStatusPageLoadFailed, err)
		return
	}
	response.OK(w, out)
}

// HandleGet returns one page.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	p, err := h.service.Get(r.Context(), chi.URLParam(r, "id"), userID(r))
	if err != nil {
		h.fail(w, r, "reading a page", ErrStatusPageLoadFailed, err)
		return
	}
	response.OK(w, p)
}

// HandlePreview returns what the public would see for a page, published or not.
func (h *Handler) HandlePreview(w http.ResponseWriter, r *http.Request) {
	p, err := h.service.Preview(r.Context(), chi.URLParam(r, "id"), userID(r))
	if err != nil {
		h.fail(w, r, "previewing a page", ErrStatusPageLoadFailed, err)
		return
	}
	response.OK(w, p)
}

// HandleCreate stores a new page.
func (h *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var in PageInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	p, err := h.service.Create(r.Context(), in, username(r), userID(r))
	if err != nil {
		h.fail(w, r, "creating a page", ErrStatusPageSaveFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "status_page.create", Severity: "info", EntityType: "status_page",
		EntityID: p.ID, EntityName: p.Slug, Details: "status page created",
	})
	if p.Published {
		h.auditPublishChange(r, p)
	}
	response.Created(w, p)
}

// HandleUpdate replaces a page.
func (h *Handler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	var in PageInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	p, wasPublished, err := h.service.Update(r.Context(), chi.URLParam(r, "id"), in, userID(r))
	if err != nil {
		h.fail(w, r, "updating a page", ErrStatusPageSaveFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "status_page.update", Severity: "info", EntityType: "status_page",
		EntityID: p.ID, EntityName: p.Slug, Details: "status page updated",
	})
	if p.Published != wasPublished {
		h.auditPublishChange(r, p)
	}
	response.OK(w, p)
}

// HandlePublish publishes or withdraws a page.
func (h *Handler) HandlePublish(w http.ResponseWriter, r *http.Request) {
	var in PublishInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	p, err := h.service.SetPublished(r.Context(), chi.URLParam(r, "id"), in.Published)
	if err != nil {
		h.fail(w, r, "publishing a page", ErrStatusPageSaveFailed, err)
		return
	}
	h.auditPublishChange(r, p)
	response.OK(w, p)
}

// HandleDelete removes a page.
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	p, err := h.service.Delete(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, "deleting a page", ErrStatusPageDeleteFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "status_page.delete", Severity: "warning", EntityType: "status_page",
		EntityID: p.ID, EntityName: p.Slug, Details: "status page deleted",
	})
	response.OK(w, p)
}

// HandlePublic serves the unauthenticated page. Every refusal is the same 404, and
// a server failure is a bare 500 with no cause, so the route reveals nothing.
func (h *Handler) HandlePublic(w http.ResponseWriter, r *http.Request) {
	p, err := h.service.Public(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		w.Header().Set("Cache-Control", "no-store")
		if errors.Is(err, ErrNotFound) {
			response.NotFoundCode(w, r, ErrStatusPageNotFound)
			return
		}
		h.app.Logger.Error("status pages: rendering a public page", "error", err)
		response.InternalErrorCode(w, r, ErrStatusPageLoadFailed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	response.OK(w, p)
}
