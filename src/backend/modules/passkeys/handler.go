// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package passkeys

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/httpx"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ticketCookie ties a ceremony to the browser that began it. It is never readable by a script.
const ticketCookie = "mcharbor_passkey"

// Handler serves the passkey routes.
type Handler struct {
	app  *router.AppDeps
	svc  *Service
	host signin.PasskeyHost
}

// NewHandler returns a Handler that signs users in through host.
func NewHandler(app *router.AppDeps, svc *Service, host signin.PasskeyHost) *Handler {
	return &Handler{app: app, svc: svc, host: host}
}

// Status is public: the login page shows the button only on the address passkeys are tied to.
type Status struct {
	Origin string `json:"origin"`
}

type nameInput struct {
	Name string `json:"name"`
}

type registerInput struct {
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

type credentialInput struct {
	Credential json.RawMessage `json:"credential"`
}

type settingsInput struct {
	Origin string `json:"origin"`
}

// Proof is a one-time stand-in for the code of a step-up.
type Proof struct {
	Proof string `json:"proof"`
}

func (h *Handler) setTicket(w http.ResponseWriter, r *http.Request, ticket string) {
	maxAge := int(challengeTTL.Seconds())
	if ticket == "" {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{Name: ticketCookie, Value: ticket, Path: "/api", HttpOnly: true, MaxAge: maxAge,
		Secure: httpx.ShouldSetSecureCookie(r, h.app.Config), SameSite: http.SameSiteStrictMode})
}

func (h *Handler) takeTicket(w http.ResponseWriter, r *http.Request) string {
	c, err := r.Cookie(ticketCookie)
	if err != nil {
		return ""
	}
	h.setTicket(w, r, "")
	return c.Value
}

// HandleStatus serves GET /api/auth/passkey/status.
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	origin, _, err := h.svc.Origin(r.Context())
	if err != nil {
		h.fail(w, r, "reading the passkey address", err)
		return
	}
	response.OK(w, Status{Origin: origin})
}

// HandleBeginLogin serves POST /api/auth/passkey/begin.
func (h *Handler) HandleBeginLogin(w http.ResponseWriter, r *http.Request) {
	if !h.host.AddressAllowed(w, r) {
		return
	}
	options, ticket, err := h.svc.BeginLogin(r.Context())
	if err != nil {
		h.fail(w, r, "starting a passkey sign-in", err)
		return
	}
	h.setTicket(w, r, ticket)
	response.OK(w, options)
}

// HandleFinishLogin serves POST /api/auth/passkey/finish. Every refusal looks the same to the caller; the
// audit log has the reason.
func (h *Handler) HandleFinishLogin(w http.ResponseWriter, r *http.Request) {
	if !h.host.AddressAllowed(w, r) {
		return
	}
	ticket := h.takeTicket(w, r)
	var in credentialInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	userID, err := h.svc.FinishLogin(r.Context(), ticket, in.Credential)
	reason := ""
	switch {
	case err == nil:
		h.host.Complete(w, r, userID)
		return
	case errors.Is(err, errOff), errors.Is(err, errChallenge):
		h.fail(w, r, "finishing a passkey sign-in", err)
		return
	case errors.Is(err, errUnknown):
		reason = "unknown"
	case errors.Is(err, errCloned):
		reason = "cloned"
	case errors.Is(err, errRejected):
		reason = "rejected"
	default:
		h.fail(w, r, "finishing a passkey sign-in", err)
		return
	}
	h.app.Logger.Warn("passkey sign-in refused", "reason", reason, "error", err)
	h.host.Refuse(w, r, reason)
}

// session returns the signed-in user and session. An API key has no session, and no business here.
func (h *Handler) session(w http.ResponseWriter, r *http.Request) (*auth.User, string, bool) {
	user, id := auth.UserFromContext(r.Context()), auth.SessionIDFromContext(r.Context())
	if user == nil || id == "" {
		response.ForbiddenCode(w, r, ErrPasskeySessionOnly)
		return nil, "", false
	}
	return user, id, true
}

// steppedUp also requires a fresh step-up window, so a hijacked session cannot plant or remove a passkey.
func (h *Handler) steppedUp(w http.ResponseWriter, r *http.Request) (*auth.User, string, bool) {
	user, id, ok := h.session(w, r)
	if !ok {
		return nil, "", false
	}
	open, err := h.app.AuthService.HasSudoWindow(r.Context(), id, signin.SudoScopePasskeys)
	if err != nil {
		h.fail(w, r, "checking the step-up window", err)
		return nil, "", false
	}
	if !open {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return nil, "", false
	}
	return user, id, true
}

// HandleList serves GET /api/passkeys.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.session(w, r)
	if !ok {
		return
	}
	h.list(w, r, user.ID)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, userID string) {
	items, err := h.svc.List(r.Context(), userID)
	if err != nil {
		h.fail(w, r, "listing passkeys", err)
		return
	}
	response.OK(w, items)
}

// HandleBeginRegister serves POST /api/passkeys/register/begin.
func (h *Handler) HandleBeginRegister(w http.ResponseWriter, r *http.Request) {
	user, session, ok := h.steppedUp(w, r)
	if !ok {
		return
	}
	options, ticket, err := h.svc.BeginRegister(r.Context(), user.ID, session)
	if err != nil {
		h.fail(w, r, "starting a passkey registration", err)
		return
	}
	h.setTicket(w, r, ticket)
	response.OK(w, options)
}

// HandleFinishRegister serves POST /api/passkeys/register/finish.
func (h *Handler) HandleFinishRegister(w http.ResponseWriter, r *http.Request) {
	user, session, ok := h.steppedUp(w, r)
	if !ok {
		return
	}
	ticket := h.takeTicket(w, r)
	var in registerInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	key, err := h.svc.FinishRegister(r.Context(), user.ID, session, ticket, in.Name, in.Credential)
	if err != nil {
		h.fail(w, r, "adding a passkey", err)
		return
	}
	h.audit(r, "passkey.added", user.ID, key.ID, key.Name)
	response.Created(w, key)
}

// HandleRename serves PATCH /api/passkeys/{passkeyId}.
func (h *Handler) HandleRename(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.session(w, r)
	if !ok {
		return
	}
	var in nameInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.svc.Rename(r.Context(), user.ID, chi.URLParam(r, "passkeyId"), in.Name); err != nil {
		h.fail(w, r, "renaming a passkey", err)
		return
	}
	response.OKMsg(w, r, MsgPasskeyRenamed)
}

// HandleDelete serves DELETE /api/passkeys/{passkeyId}.
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.steppedUp(w, r)
	if !ok {
		return
	}
	h.remove(w, r, user.ID)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request, userID string) {
	id := chi.URLParam(r, "passkeyId")
	if err := h.svc.Delete(r.Context(), userID, id); err != nil {
		h.fail(w, r, "removing a passkey", err)
		return
	}
	h.audit(r, "passkey.removed", userID, id, "")
	response.OKMsg(w, r, MsgPasskeyRemoved)
}

// HandleListFor serves GET /api/users/{id}/passkeys.
func (h *Handler) HandleListFor(w http.ResponseWriter, r *http.Request) {
	h.list(w, r, chi.URLParam(r, "id"))
}

// HandleDeleteFor serves DELETE /api/users/{id}/passkeys/{passkeyId}, for a user who lost a device.
func (h *Handler) HandleDeleteFor(w http.ResponseWriter, r *http.Request) {
	h.remove(w, r, chi.URLParam(r, "id"))
}

// HandleBeginStepUp serves POST /api/passkeys/step-up/begin.
func (h *Handler) HandleBeginStepUp(w http.ResponseWriter, r *http.Request) {
	user, session, ok := h.session(w, r)
	if !ok {
		return
	}
	options, ticket, err := h.svc.BeginStepUp(r.Context(), user.ID, session)
	if err != nil {
		h.fail(w, r, "starting a passkey check", err)
		return
	}
	h.setTicket(w, r, ticket)
	response.OK(w, options)
}

// HandleFinishStepUp serves POST /api/passkeys/step-up/finish: it answers a proof the dialog sends to
// POST /api/auth/sudo in place of a code, so every step-up in McHarbor takes a passkey.
func (h *Handler) HandleFinishStepUp(w http.ResponseWriter, r *http.Request) {
	user, session, ok := h.session(w, r)
	if !ok {
		return
	}
	ticket := h.takeTicket(w, r)
	var in credentialInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.svc.FinishStepUp(r.Context(), user.ID, session, ticket, in.Credential); err != nil {
		h.fail(w, r, "finishing a passkey check", err)
		return
	}
	proof, err := h.app.AuthService.MintStepUpProof(r.Context(), user.ID, session)
	if err != nil {
		h.fail(w, r, "making a step-up proof", err)
		return
	}
	response.NoStore(w)
	response.OK(w, Proof{Proof: proof})
}

// HandleSettings serves GET /api/passkeys/settings.
func (h *Handler) HandleSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Settings(r.Context())
	if err != nil {
		h.fail(w, r, "reading the passkey settings", err)
		return
	}
	response.OK(w, out)
}

// HandleSaveSettings serves PUT /api/passkeys/settings.
func (h *Handler) HandleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	before, _, err := h.svc.Origin(r.Context())
	if err != nil {
		h.fail(w, r, "reading the passkey address", err)
		return
	}
	after, err := h.svc.SetOrigin(r.Context(), in.Origin)
	if err != nil {
		h.fail(w, r, "saving the passkey address", err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "passkey.settings_changed", Severity: "warning", EntityType: "settings", EntityID: originKey,
		Details: "from=" + before + " to=" + after})
	h.HandleSettings(w, r)
}

func (h *Handler) audit(r *http.Request, action, userID, id, name string) {
	h.app.AuditLog.Log(r, audit.Entry{Action: action, Severity: "warning", EntityType: "passkey", EntityID: id, EntityName: name,
		Details: "target_user_id=" + userID})
}

// fail answers err with its own code; anything unexpected is a 500 with the cause logged.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, doing string, err error) {
	for _, known := range []struct {
		err    error
		status int
		code   i18n.MsgCode
	}{
		{errOff, http.StatusConflict, ErrPasskeyOff},
		{errChallenge, http.StatusBadRequest, ErrPasskeyExpired},
		{errCloned, http.StatusForbidden, ErrPasskeyCloned},
		{errRejected, http.StatusBadRequest, ErrPasskeyRejected},
		{errUnknown, http.StatusBadRequest, ErrPasskeyRejected},
		{errTooMany, http.StatusConflict, ErrPasskeyTooMany},
		{errNone, http.StatusConflict, ErrPasskeyNone},
		{errNotFound, http.StatusNotFound, ErrPasskeyNotFound},
		{errInvalidName, http.StatusBadRequest, ErrPasskeyName},
		{errAlreadyPresent, http.StatusConflict, ErrPasskeyPresent},
		{errBadOrigin, http.StatusBadRequest, ErrPasskeyOrigin},
	} {
		if errors.Is(err, known.err) {
			h.app.Logger.Warn("passkeys: "+doing+" refused", "error", err)
			response.ErrCode(w, r, known.status, known.code)
			return
		}
	}
	h.app.Logger.Error("passkeys: "+doing+" failed", "error", err)
	response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
}
