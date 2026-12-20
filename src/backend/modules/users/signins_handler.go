// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// HandleMySignIns lists the caller's own sign-in history. The user comes from the session
// only, never from a parameter, so it cannot reach another account.
// GET /auth/sign-ins
func (h *Handler) HandleMySignIns(w http.ResponseWriter, r *http.Request) {
	current := auth.UserFromContext(r.Context())
	if current == nil || current.ID == "" {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	h.writeSignIns(w, r, current.ID)
}

// HandleUserSignIns lists one user's sign-in history for an administrator.
// GET /users/{id}/sign-ins
func (h *Handler) HandleUserSignIns(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	exists, err := h.service.Exists(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("users: sign-in history lookup failed", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrUserSignInListFailed, err)
		return
	}
	if !exists {
		response.NotFoundCode(w, r, i18n.ErrUserNotFound)
		return
	}
	h.writeSignIns(w, r, id)
}

func (h *Handler) writeSignIns(w http.ResponseWriter, r *http.Request, userID string) {
	page, perPage := response.ParsePagination(r)
	items, total, err := h.service.ListSignIns(r.Context(), userID, page, perPage)
	if err != nil {
		h.app.Logger.Error("users: list sign-ins failed", "error", err, "id", userID)
		response.InternalErrorCause(w, r, ErrUserSignInListFailed, err)
		return
	}
	response.Paginated(w, items, total, page, perPage)
}

// HandleSignInFeed lists every user's sign-in attempts inside an optional window, for the
// reporting plugin. It needs sessions.view like the per-user history, because addresses are session data.
// GET /users/sign-ins
func (h *Handler) HandleSignInFeed(w http.ResponseWriter, r *http.Request) {
	since, okSince := parseFeedTime(r.URL.Query().Get("since"))
	until, okUntil := parseFeedTime(r.URL.Query().Get("until"))
	if !okSince || !okUntil {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	page, perPage := response.ParsePagination(r)
	items, total, err := h.service.ListSignInFeed(r.Context(), since, until, page, perPage)
	if err != nil {
		h.app.Logger.Error("users: list sign-in feed failed", "error", err)
		response.InternalErrorCause(w, r, ErrUserSignInListFailed, err)
		return
	}
	response.Paginated(w, items, total, page, perPage)
}

// parseFeedTime reads an optional RFC3339 bound; empty is open and a malformed value is refused.
func parseFeedTime(raw string) (time.Time, bool) {
	if raw == "" {
		return time.Time{}, true
	}
	t, err := time.Parse(time.RFC3339, raw)
	return t, err == nil
}
