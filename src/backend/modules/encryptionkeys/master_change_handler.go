// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// requireStepUp refuses an API key, and a session without a live step-up window: neither a leaked key
// nor a stolen cookie alone may replace the master key. It answers the refusal itself.
func (h *Handler) requireStepUp(w http.ResponseWriter, r *http.Request) bool {
	if rbac.APIKeyFromContext(r.Context()) != nil {
		response.ForbiddenCode(w, r, ErrEncryptionMasterNeedsSession)
		return false
	}
	if h.app == nil || h.app.AuthService == nil {
		return true
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if err != nil || cookie.Value == "" {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return false
	}
	// The vault's own scope: replacing the key that protects every secret asks no less than reading one.
	ok, err := h.app.AuthService.HasSudoWindow(r.Context(), cookie.Value, auth.SudoScopeSecretsReveal)
	if err != nil {
		h.logger().Error("checking the step-up window for the master key failed", "error", err)
	}
	if err != nil || !ok {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return false
	}
	return true
}

// refuseMaster answers the refusals of a master key change, reporting whether it did.
func refuseMaster(w http.ResponseWriter, r *http.Request, err error) bool {
	for _, c := range []struct {
		err  error
		code i18n.MsgCode
	}{
		{ErrMasterSealOn, ErrEncryptionMasterSealOn},
		{ErrMasterDemo, ErrEncryptionMasterDemo},
		{ErrMasterPending, ErrEncryptionMasterPending},
		{ErrMasterNoPending, ErrEncryptionMasterNoPending},
		{ErrMasterInUse, ErrEncryptionMasterInUse},
		{ErrMasterPreviousInUse, ErrEncryptionMasterPreviousInUse},
		{ErrMasterNodesOffline, ErrEncryptionMasterNodesOffline},
		{ErrMasterBusy, ErrEncryptionMasterBusy},
		{ErrMasterUnavailable, ErrEncryptionMasterChangeFailed},
	} {
		if errors.Is(err, c.err) {
			response.ConflictCode(w, r, c.code)
			return true
		}
	}
	return refuse(w, r, err)
}

// HandleMasterChange serves POST /api/encryption/master-key. The new key is in the answer once, and only
// when the operator has to put it in place; nothing stores or logs it.
func (h *Handler) HandleMasterChange(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	if !h.requireStepUp(w, r) {
		return
	}
	var in MasterChangeInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.d.Master.Change(r.Context(), user.ID, in)
	if err != nil {
		if refuseMaster(w, r, err) {
			return
		}
		h.logger().Error("changing the master key failed", "error", err)
		h.audit(r, audit.Entry{Action: ActionMasterPrepare, Severity: "warning", EntityType: "encryption_key",
			Details: "changing the master key failed"})
		response.InternalErrorCause(w, r, ErrEncryptionMasterChangeFailed, err)
		return
	}
	details := "a new master key was made; it takes effect when every server restarted with it"
	if res.Live {
		details = "a new master key replaced the key file in the data directory"
	}
	h.audit(r, audit.Entry{Action: ActionMasterPrepare, Severity: "warning", EntityType: "encryption_key", Details: details})
	w.Header().Set("Cache-Control", "no-store")
	response.OK(w, res)
}

// HandleMasterCancel serves DELETE /api/encryption/master-key: the old key stays.
func (h *Handler) HandleMasterCancel(w http.ResponseWriter, r *http.Request) {
	if !h.requireStepUp(w, r) {
		return
	}
	if err := h.svc.d.Master.Cancel(r.Context()); err != nil {
		if refuseMaster(w, r, err) {
			return
		}
		h.logger().Error("cancelling the master key change failed", "error", err)
		response.InternalErrorCause(w, r, ErrEncryptionMasterChangeFailed, err)
		return
	}
	h.audit(r, audit.Entry{Action: ActionMasterCancel, Severity: "warning", EntityType: "encryption_key", Details: "the prepared master key change was cancelled"})
	response.OK(w, map[string]bool{"cancelled": true})
}
