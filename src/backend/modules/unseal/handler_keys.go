// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

func openersLabel(o Openers) string {
	if o.shamir() {
		return fmt.Sprintf("%d of %d shares", o.ShareThreshold, o.ShareCount)
	}
	return "passphrase"
}

func (h *Handler) auditSeal(r *http.Request, action, details string) {
	h.audit(r, audit.Entry{Action: action, Severity: "warning", EntityType: "seal", EntityID: core.ConfigRowID, Details: details})
}

// HandleRekey serves POST /api/seal/rekey; everything in the answer is shown once.
func (h *Handler) HandleRekey(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in RekeyInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.Rekey(r.Context(), user.ID, in)
	if err != nil {
		h.refuse(w, r, methodOf(in.Credential), err)
		return
	}
	response.NoStore(w)
	h.auditSeal(r, core.ActionRekeyed, fmt.Sprintf("new master key, now opened with %s; recovery key %t, auto-unseal keys reissued %d, data key rotation started %t",
		openersLabel(in.New), res.RecoveryKey != "", len(res.AutoUnsealKeys), res.RotationStarted))
	response.OK(w, res)
}

// HandleReshare serves POST /api/seal/reshare; new shares are shown once.
func (h *Handler) HandleReshare(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in ReshareInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.Reshare(r.Context(), user.ID, in)
	if err != nil {
		h.refuse(w, r, methodOf(in.Credential), err)
		return
	}
	response.NoStore(w)
	h.auditSeal(r, core.ActionReshared, "the seal is now opened with "+openersLabel(in.New)+"; the old shares or passphrase no longer work")
	response.OK(w, res)
}

// HandleCreateAutoUnseal serves POST /api/seal/auto-unseal; the file content is shown once.
func (h *Handler) HandleCreateAutoUnseal(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in AutoUnsealInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.CreateAutoUnseal(r.Context(), user.ID, in)
	if err != nil {
		h.refuse(w, r, methodOf(in.Credential), err)
		return
	}
	response.NoStore(w)
	h.auditSeal(r, core.ActionAutoUnsealCreated, fmt.Sprintf("auto-unseal key %q created (envelope %s)", res.Label, res.ID))
	response.OK(w, res)
}

// HandleRevokeAutoUnseal serves DELETE /api/seal/auto-unseal/{id}.
func (h *Handler) HandleRevokeAutoUnseal(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.manageCaller(w, r); !ok {
		return
	}
	id := chi.URLParam(r, "id")
	label, err := h.svc.RevokeAutoUnseal(r.Context(), id)
	if err != nil {
		h.refuse(w, r, "", err)
		return
	}
	h.auditSeal(r, core.ActionAutoUnsealRevoked, fmt.Sprintf("auto-unseal key %q revoked (envelope %s)", label, id))
	response.OK(w, nil)
}

// HandleStartSession serves POST /api/seal/sessions: ask the holders for a quorum the caller can use once.
func (h *Handler) HandleStartSession(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	res, err := h.svc.StartSession(r.Context(), user.ID)
	if err != nil {
		h.refuse(w, r, "", err)
		return
	}
	h.auditSeal(r, core.ActionSessionStarted, fmt.Sprintf("%s asked the holders for %d shares", user.Username, res.Need))
	response.OK(w, res)
}

// HandleCancelSession serves DELETE /api/seal/sessions.
func (h *Handler) HandleCancelSession(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.manageCaller(w, r); !ok {
		return
	}
	if err := h.svc.CancelSession(r.Context()); err != nil {
		h.refuse(w, r, "", err)
		return
	}
	h.auditSeal(r, core.ActionSessionCancelled, "the open request for shares was cancelled")
	response.OK(w, nil)
}

// HandoverInput carries the pairing code the sealed node shows.
type HandoverInput struct {
	Code string `json:"code"`
}

// HandleHandover serves POST /api/seal/nodes/{id}/handover: hand the key to one sealed node.
func (h *Handler) HandleHandover(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.manageCaller(w, r); !ok {
		return
	}
	var in HandoverInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.svc.Handover(r.Context(), chi.URLParam(r, "id"), in.Code); err != nil {
		h.refuse(w, r, "", err)
		return
	}
	response.OK(w, nil)
}
