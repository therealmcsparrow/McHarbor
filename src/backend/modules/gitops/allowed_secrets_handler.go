// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// HandleSetAllowedSecrets replaces the vault secrets a deploy from the stack's repository may
// reference. The route takes gitops.manage; this adds stacks.manage on the stack and, in the
// service, secrets.use on every newly listed secret at its scope.
func (h *Handler) HandleSetAllowedSecrets(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	name := chi.URLParam(r, "name")
	var in AllowedSecretsInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if !h.requireStackManageFor(w, r, user.ID, name, ErrGitopsAllowedSecretsNeedsStacks) {
		return
	}
	src, added, removed, err := h.service.SetAllowedSecrets(r.Context(), name, user.ID, in.Secrets)
	var denied *AllowedSecretDeniedError
	switch {
	case errors.As(err, &denied):
		response.ErrCodeWithData(w, r, http.StatusForbidden, ErrGitopsAllowedSecretsDenied, map[string]string{"secret": denied.Secret})
		return
	case errors.Is(err, ErrAllowedSecretsInvalid):
		response.BadRequestCause(w, r, ErrGitopsAllowedSecretsInvalid, err)
		return
	case err != nil:
		if !errors.Is(err, ErrWritebackNotLinked) {
			h.app.Logger.Error("gitops: saving a stack's allowed vault secrets failed", "error", err, "stack", name)
		}
		writeWritebackError(w, r, err, ErrGitopsWritebackSaveFailed)
		return
	}
	h.audit(r, user, audit.Entry{
		Action:     "gitops.stack_source.allowed_secrets",
		Severity:   "warning",
		EntityType: "stack",
		EntityID:   src.StackID,
		EntityName: name,
		Details:    "added=" + strings.Join(added, ",") + " removed=" + strings.Join(removed, ",") + " now=" + strings.Join(src.AllowedSecrets, ","),
	})
	response.OK(w, src)
}
