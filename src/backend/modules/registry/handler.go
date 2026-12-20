// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package registry manages the container image registries McHarbor pulls from and their credentials.
package registry

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Registry represents a container registry configuration.
type Registry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"` // encrypted at rest; omitted in list responses
	// PasswordLink names the vault secret the password links, or is null for an own value.
	PasswordLink *secrets.LinkView `json:"passwordLink"`
	IsDefault    bool              `json:"isDefault"`
	CreatedAt    string            `json:"createdAt"`
	UpdatedAt    string            `json:"updatedAt"`
}

// CreateRegistryInput is the request body for adding a registry. Password is an
// own value, PasswordSecretID links a vault secret instead; not both.
type CreateRegistryInput struct {
	Name             string `json:"name"`
	URL              string `json:"url"`
	Username         string `json:"username"`
	Password         string `json:"password"`
	PasswordSecretID string `json:"passwordSecretId,omitempty"`
}

// UpdateRegistryInput is the request body for updating a registry. An omitted
// password keeps the current value or link; PasswordUnlink leaves it empty.
type UpdateRegistryInput struct {
	Name             *string `json:"name"`
	URL              *string `json:"url"`
	Username         *string `json:"username"`
	Password         *string `json:"password"`
	PasswordSecretID string  `json:"passwordSecretId,omitempty"`
	PasswordUnlink   bool    `json:"passwordUnlink,omitempty"`
	IsDefault        *bool   `json:"isDefault"`
}

// Handler holds dependencies for registry HTTP handlers.
type Handler struct {
	app     *router.AppDeps
	service *Service
}

// NewHandler creates a new registry handler.
func NewHandler(app *router.AppDeps) *Handler {
	svc := NewService(app.DB, app.Encryption)
	if app.RBACService != nil {
		svc.WithAuthorizer(app.RBACService.DenyAware())
	}
	return &Handler{app: app, service: svc}
}

// respondLinkError answers a link failure with its i18n code and reports
// whether it was one; a 403 carries no cause, every other status does.
func (h *Handler) respondLinkError(w http.ResponseWriter, r *http.Request, err error) bool {
	if secrets.RespondExpired(w, r, h.expiryViewer(), ErrRegistrySecretExpired, ErrRegistrySecretExpiredHidden, err) {
		return true
	}
	code, status, ok := linkErrorStatus(err)
	if !ok {
		return false
	}
	switch status {
	case http.StatusForbidden:
		response.ForbiddenCode(w, r, code)
	case http.StatusBadRequest:
		response.BadRequestCause(w, r, code, err)
	case http.StatusNotFound:
		response.NotFoundCause(w, r, code, err)
	default:
		response.ConflictCause(w, r, code, err)
	}
	return true
}

// auditLink records a password link or unlink against the registry row.
func (h *Handler) auditLink(r *http.Request, action string, reg *Registry, secretID string) {
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     action,
		EntityType: "registry",
		EntityID:   reg.ID,
		EntityName: reg.Name,
		Details:    "field=password secret=" + secretID,
	})
}

func actingUserID(r *http.Request) string {
	if u := auth.RequireAuth(r); u != nil {
		return u.ID
	}
	return ""
}

// HandleList returns a paginated list of registries.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	page, perPage := response.ParsePagination(r)

	items, total, err := h.service.List(r.Context(), page, perPage)
	if err != nil {
		h.app.Logger.Error("registry: list error", "error", err)
		response.InternalErrorCause(w, r, ErrRegistryListFailed, err)
		return
	}

	response.Paginated(w, items, total, page, perPage)
}

// HandleCreate adds a new registry.
func (h *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var input CreateRegistryInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}

	if input.Name == "" {
		response.BadRequestCode(w, r, ErrRegistryNameRequired)
		return
	}
	if input.URL == "" {
		response.BadRequestCode(w, r, ErrRegistryUrlRequired)
		return
	}

	reg, err := h.service.Create(r.Context(), actingUserID(r), input)
	if err != nil {
		h.app.Logger.Error("registry: create error", "error", err)
		if h.respondLinkError(w, r, err) {
			return
		}
		response.InternalErrorCause(w, r, ErrRegistryCreateFailed, err)
		return
	}

	if input.PasswordSecretID != "" {
		h.auditLink(r, "link_registry_password", reg, input.PasswordSecretID)
	}
	response.Created(w, reg)
}

// HandleGet returns a single registry (password omitted).
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	reg, err := h.service.ByID(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("registry: get error", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrRegistryFailed, err)
		return
	}
	if reg == nil {
		response.NotFoundCode(w, r, ErrRegistryNotFound)
		return
	}

	response.OK(w, reg)
}

// HandleUpdate updates an existing registry.
func (h *Handler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var input UpdateRegistryInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}

	reg, change, err := h.service.Update(r.Context(), actingUserID(r), id, input)
	if err != nil {
		h.app.Logger.Error("registry: update error", "error", err, "id", id)
		if reg != nil {
			// A step failed after the link had committed: the link is still on record.
			h.auditLinkChange(r, reg, change)
		}
		if h.respondLinkError(w, r, err) {
			return
		}
		response.InternalErrorCause(w, r, ErrRegistryUpdateFailed, err)
		return
	}
	if reg == nil {
		response.NotFoundCode(w, r, ErrRegistryNotFound)
		return
	}
	h.auditLinkChange(r, reg, change)

	response.OK(w, reg)
}

// auditLinkChange records the link and unlink an update made.
func (h *Handler) auditLinkChange(r *http.Request, reg *Registry, change LinkChange) {
	if change.LinkedSecretID != "" {
		h.auditLink(r, "link_registry_password", reg, change.LinkedSecretID)
	}
	if change.Unlinked {
		h.auditLink(r, "unlink_registry_password", reg, "")
	}
}

// HandleDelete removes a registry.
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	deleted, err := h.service.Delete(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("registry: delete error", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrRegistryRemoveFailed, err)
		return
	}
	if !deleted {
		response.NotFoundCode(w, r, ErrRegistryNotFound)
		return
	}

	response.NoContent(w)
}

// HandleTestConnection tests the registry connection.
func (h *Handler) HandleTestConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.TestConnection(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("registry: test connection error", "error", err, "id", id)
		if h.respondLinkError(w, r, err) {
			return
		}
		response.InternalErrorCause(w, r, ErrRegistryFailed, err)
		return
	}
	if result == nil {
		response.NotFoundCode(w, r, ErrRegistryNotFound)
		return
	}

	response.OK(w, result)
}
