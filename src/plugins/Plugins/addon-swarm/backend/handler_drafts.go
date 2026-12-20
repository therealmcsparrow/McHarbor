// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-swarm/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-swarm/backend/internal/response"
	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// stackImportRequest is the stack-import capability's body, as the host importer sends it:
// Content is the compose file as read, Env its KEY=VALUE text, Origin where it came from.
type stackImportRequest struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Env     string `json:"env"`
	Origin  string `json:"origin"`
}

// stackImportReply is what the importer records: the draft's id as its reference.
type stackImportReply struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
}

// maxOriginLen bounds the free-text origin a draft keeps.
const maxOriginLen = 500

// respondDraftErr maps the draft errors onto codes; anything else is logged by the caller first.
func (h *Handler) respondDraftErr(w http.ResponseWriter, r *http.Request, err error, fallback i18n.MsgCode) {
	switch {
	case errors.Is(err, ErrDraftNotFound):
		response.NotFoundCause(w, r, i18n.ErrSwarmStackDraftNotFound, err)
	case errors.Is(err, ErrDraftExists):
		response.ConflictCause(w, r, i18n.ErrSwarmStackDraftExists, err)
	case errors.Is(err, ErrDraftInvalid):
		response.BadRequestCause(w, r, i18n.ErrSwarmStackDraftInvalid, err)
	case errors.Is(err, ErrDraftStore):
		response.ErrCodeCause(w, r, http.StatusServiceUnavailable, fallback, err)
	default:
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// HandleStackImport records a stack the host importer read from another tool, without deploying
// it: the stack-import capability's import route.
// POST /swarm/stacks/import?env=envId
func (h *Handler) HandleStackImport(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	var req stackImportRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	origin := strings.TrimSpace(req.Origin)
	if len(origin) > maxOriginLen {
		origin = origin[:maxOriginLen]
	}
	d, err := h.drafts.create(r.Context(), envID, strings.TrimSpace(req.Name), req.Content, req.Env, origin, user.ID)
	if err != nil {
		h.logger.Error("swarm stack import failed", "env", envID, "name", req.Name, "error", err)
		h.respondDraftErr(w, r, err, i18n.ErrSwarmStackDraftFailed)
		return
	}
	h.audit(r, auditEntry{Action: "imported", EntityType: "swarm_stack", EntityID: d.ID, EntityName: d.Name,
		Details: origin, EnvironmentID: envID})
	response.OK(w, stackImportReply{Ref: d.ID, Name: d.Name})
}

// HandleStackDraftList lists the environment's recorded, not deployed stacks.
// GET /swarm/stack-drafts?env=envId
func (h *Handler) HandleStackDraftList(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	drafts, err := h.drafts.list(r.Context(), envID)
	if err != nil {
		h.logger.Error("swarm stack draft list failed", "env", envID, "error", err)
		h.respondDraftErr(w, r, err, i18n.ErrSwarmStackDraftFailed)
		return
	}
	response.OK(w, drafts)
}

// HandleStackDraftDeploy deploys a recorded stack with its env substituted, then forgets the draft.
// A deploy the cluster rejects keeps the draft and answers with the per-service reasons.
// POST /swarm/stack-drafts/{id}/deploy?env=envId
func (h *Handler) HandleStackDraftDeploy(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	d, err := h.drafts.get(r.Context(), envID, chi.URLParam(r, "id"))
	if err != nil {
		h.logger.Error("swarm stack draft read failed", "env", envID, "error", err)
		h.respondDraftErr(w, r, err, i18n.ErrSwarmStackDraftFailed)
		return
	}
	compose, err := interpolate(d.Compose, parseEnvText(d.Env))
	if err != nil {
		response.BadRequestCause(w, r, i18n.ErrSwarmStackDraftInvalid, err)
		return
	}
	result, err := h.svc.DeployStack(r.Context(), envID, d.Name, compose, false)
	if err != nil {
		if errors.Is(err, ErrStackRejected) {
			h.audit(r, auditEntry{Action: "deploy_rejected", EntityType: "swarm_stack", EntityName: d.Name, EnvironmentID: envID})
			response.BadRequestCodeWithData(w, r, i18n.ErrSwarmStackRejected, result)
			return
		}
		h.logger.Error("swarm stack draft deploy failed", "env", envID, "name", d.Name, "error", err)
		h.respondSwarmErr(w, r, err, i18n.ErrSwarmStackDeployFailed)
		return
	}
	if err := h.drafts.remove(r.Context(), envID, d.ID); err != nil {
		h.logger.Error("removing a deployed swarm stack draft failed", "env", envID, "draft", d.ID, "error", err)
	}
	h.audit(r, auditEntry{Action: "deploy", EntityType: "swarm_stack", EntityID: d.ID, EntityName: d.Name,
		Details: stackDetail(result), EnvironmentID: envID})
	response.OK(w, result)
}

// HandleStackDraftRemove discards a recorded stack; nothing was deployed, so nothing else changes.
// DELETE /swarm/stack-drafts/{id}?env=envId
func (h *Handler) HandleStackDraftRemove(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	id := chi.URLParam(r, "id")
	if err := h.drafts.remove(r.Context(), envID, id); err != nil {
		h.logger.Error("swarm stack draft remove failed", "env", envID, "draft", id, "error", err)
		h.respondDraftErr(w, r, err, i18n.ErrSwarmStackDraftFailed)
		return
	}
	h.audit(r, auditEntry{Action: "draft_removed", Severity: "warning", EntityType: "swarm_stack", EntityID: id, EnvironmentID: envID})
	response.OK(w, map[string]bool{"removed": true})
}
