// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// webhookNameMax bounds a webhook's display name.
const webhookNameMax = 100

// HandleListWebhooks returns the configured registry webhooks without their secrets.
func (h *Handler) HandleListWebhooks(w http.ResponseWriter, r *http.Request) {
	list, err := h.webhooks.List(r.Context())
	if err != nil {
		h.app.Logger.Error("updates: listing webhooks", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateWebhookFailed, err)
		return
	}
	response.OK(w, list)
}

// HandleCreateWebhook creates a webhook and returns its secret once.
func (h *Handler) HandleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	var in CreateWebhookInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > webhookNameMax {
		response.BadRequestCode(w, r, ErrUpdateWebhookInvalidName)
		return
	}
	if !validWebhookKind(in.Kind) {
		response.BadRequestCode(w, r, ErrUpdateWebhookInvalidKind)
		return
	}
	created, err := h.webhooks.Create(r.Context(), in)
	if errors.Is(err, ErrWebhookScopeInvalid) {
		response.BadRequestCode(w, r, ErrUpdateWebhookScope)
		return
	}
	if err != nil {
		h.app.Logger.Error("updates: creating a webhook", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateWebhookFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "container_update.webhook_create", Severity: "warning", EntityType: "update_webhook",
		EntityID: created.ID, EntityName: created.Name, Details: "created a " + created.Kind + " registry webhook; its secret was shown",
	})
	response.Created(w, created)
}

// HandleSetWebhookScope limits a webhook to the policies and environments in the body;
// an empty list lifts the limit on that axis.
func (h *Handler) HandleSetWebhookScope(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "webhookId")
	var in WebhookScopeInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	updated, err := h.webhooks.SetScope(r.Context(), id, in)
	switch {
	case errors.Is(err, ErrWebhookNotFound):
		response.NotFoundCode(w, r, ErrUpdateWebhookNotFound)
		return
	case errors.Is(err, ErrWebhookScopeInvalid):
		response.BadRequestCode(w, r, ErrUpdateWebhookScope)
		return
	case err != nil:
		h.app.Logger.Error("updates: scoping a webhook", "error", err, "webhook", id)
		response.InternalErrorCause(w, r, ErrUpdateWebhookFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "container_update.webhook_scope", Severity: "warning", EntityType: "update_webhook",
		EntityID: updated.ID, EntityName: updated.Name,
		Details: fmt.Sprintf("scoped to %d policies and %d environments (0 means no limit)", len(updated.PolicyIDs), len(updated.EnvironmentIDs)),
	})
	response.OK(w, updated)
}

// HandleRotateWebhook replaces a webhook's secret and returns the new one once.
func (h *Handler) HandleRotateWebhook(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "webhookId")
	rotated, err := h.webhooks.Rotate(r.Context(), id)
	if errors.Is(err, ErrWebhookNotFound) {
		response.NotFoundCode(w, r, ErrUpdateWebhookNotFound)
		return
	}
	if err != nil {
		h.app.Logger.Error("updates: rotating a webhook secret", "error", err, "webhook", id)
		response.InternalErrorCause(w, r, ErrUpdateWebhookFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "container_update.webhook_rotate", Severity: "warning", EntityType: "update_webhook",
		EntityID: rotated.ID, EntityName: rotated.Name, Details: "rotated the secret; the previous one no longer authenticates",
	})
	response.OK(w, rotated)
}

// HandleDeleteWebhook removes a webhook; its URL answers refusals from then on.
func (h *Handler) HandleDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "webhookId")
	removed, err := h.webhooks.Delete(r.Context(), id)
	if errors.Is(err, ErrWebhookNotFound) {
		response.NotFoundCode(w, r, ErrUpdateWebhookNotFound)
		return
	}
	if err != nil {
		h.app.Logger.Error("updates: deleting a webhook", "error", err, "webhook", id)
		response.InternalErrorCause(w, r, ErrUpdateWebhookFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "container_update.webhook_delete", Severity: "warning", EntityType: "update_webhook",
		EntityID: removed.ID, EntityName: removed.Name,
	})
	response.NoContent(w)
}

// HandleWebhookDelivery is the public registry endpoint. It authenticates the
// raw body before reading the payload, refuses a replayed delivery id, and
// answers every authentication failure with the same code.
func (h *Handler) HandleWebhookDelivery(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	body, err := io.ReadAll(io.LimitReader(r.Body, maxUpdateWebhookBody+1))
	if err != nil || len(body) > maxUpdateWebhookBody {
		response.BadRequestCode(w, r, ErrUpdateWebhookRefused)
		return
	}
	hook, err := h.webhooks.Verify(r.Context(), id, body, WebhookRequest{Header: r.Header, Query: r.URL.Query()})
	if unseal.Refuse(w, r, err) {
		return
	}
	if err != nil {
		if !errors.Is(err, ErrWebhookSignature) && !errors.Is(err, ErrWebhookNotFound) {
			h.app.Logger.Error("updates: verifying a webhook delivery failed", "error", err, "webhook", id)
		}
		response.UnauthorizedCode(w, r, ErrUpdateWebhookRefused)
		return
	}
	if h.runner == nil || h.runner.trigger == nil {
		response.ServiceUnavailableCause(w, r, ErrUpdateRunnerUnavailable, ErrRunnerNotWired)
		return
	}
	if err := checkDeliveryFresh(hook.Kind, r.Header, body, h.webhooks.now()); err != nil {
		response.BadRequestCode(w, r, ErrUpdateWebhookStale)
		return
	}
	if err := h.webhooks.Remember(r.Context(), id, deliveryID(hook.Kind, r.Header, body)); err != nil {
		if errors.Is(err, ErrWebhookReplay) {
			response.ConflictCode(w, r, ErrUpdateWebhookReplay)
			return
		}
		h.app.Logger.Error("updates: recording a webhook delivery failed", "error", err, "webhook", id)
		response.InternalErrorCause(w, r, ErrUpdateWebhookFailed, err)
		return
	}
	pushes, err := parseImagePush(hook.Kind, r.Header, body)
	if err != nil {
		h.webhooks.Touch(r.Context(), id, "ignored")
		response.OK(w, WebhookAccepted{Reason: "ignored"})
		return
	}
	started, reason := 0, ""
	for _, p := range pushes { // bounded by maxUpdateWebhookBody
		res := h.runner.trigger.Enqueue(h.app.ContextOrBackground(), "webhook", ImageScope{Repo: p.Repo, Tag: p.Tag, EnvIDs: hook.EnvironmentIDs, PolicyIDs: hook.PolicyIDs}) //nolint:contextcheck // the run outlives the delivery that started it
		started += res.Started
		switch {
		case res.Disabled:
			reason = "runner off"
		case res.Debounce && reason == "":
			reason = "debounced"
		}
	}
	h.webhooks.Touch(r.Context(), id, "accepted")
	response.OK(w, WebhookAccepted{Started: started, Reason: reason})
}
