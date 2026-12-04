// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/response"
)

// handleSBOM returns this host's own verdict on one release's SBOM and its dependency list. A release without an
// SBOM or from an unverified source answers 200 with that state, so a script can tell "none" from "failed".
func (h *Handler) handleSBOM(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if slug == "" {
		response.BadRequestCode(w, r, ErrPluginSlugRequired)
		return
	}
	report, err := h.svc.SBOMFor(r.Context(), slug, r.URL.Query().Get("version"))
	switch {
	case errors.Is(err, ErrPluginNotFound):
		response.NotFoundCode(w, r, ErrCodePluginNotFound)
		return
	case err != nil:
		slog.Error("plugin sbom: verification could not run", "slug", slug, "error", err)
		response.InternalErrorCause(w, r, ErrPluginSBOMUnreadable, err)
		return
	}
	response.OK(w, report)
}
