// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"log/slog"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// catalogTrustHandler reports each catalog source's trust state with the refusal message in the
// caller's language, which the Store banner and `mcharbor plugin catalog trust` show verbatim.
// Source URLs are what the sources API keeps behind settings.view, so seeURLs gates them here too.
func (h *Handler) catalogTrustHandler(seeURLs func(*http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status, err := h.svc.CatalogTrust(r.Context())
		if err != nil {
			slog.Error("plugin catalog trust status failed", "error", err)
			response.InternalErrorCause(w, r, ErrPluginCatalogTrustStatusFails, err)
			return
		}
		showURLs := seeURLs != nil && seeURLs(r)
		lang := i18n.FromContext(r.Context())
		for i := range status.Sources {
			if !showURLs {
				status.Sources[i].URL = ""
			}
			if code := status.Sources[i].Code; code != "" {
				status.Sources[i].Message = i18n.T(lang, i18n.MsgCode(code))
			}
		}
		response.OK(w, status)
	}
}

// settingsViewGate turns a permission check into the URL gate, hiding URLs when the check fails.
func settingsViewGate(allowed func(*http.Request) (bool, error)) func(*http.Request) bool {
	return func(r *http.Request) bool {
		ok, err := allowed(r)
		if err != nil {
			slog.Error("plugin catalog trust: settings.view check failed", "error", err)
			return false
		}
		return ok
	}
}

// handleCatalogTrust is the named route handler for the trust status, so the generated
// operationId stays catalogTrust instead of the anonymous closure's func1.
func (h *Handler) handleCatalogTrust(w http.ResponseWriter, r *http.Request) {
	h.catalogTrustHandler(h.seeURLs)(w, r)
}
