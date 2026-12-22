// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
	"github.com/therealmcsparrow/mcharbor/core/httpx"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

const passkeyMethod = "passkey"

// passkeyHost implements signin.PasskeyHost over the password login's own refusal, cookie and history code.
type passkeyHost struct{ h *Handler }

func newPasskeyHost(app *router.AppDeps, notices usernotice.Notifier) signin.PasskeyHost {
	h := NewHandler(app)
	h.notices = notices
	return &passkeyHost{h: h}
}

func (p *passkeyHost) AddressAllowed(w http.ResponseWriter, r *http.Request) bool {
	res := p.h.app.AuthService.ExternalAddressGateContext(r.Context(), "", resolveLoginClient(p.h.app, r))
	if res == nil {
		return true
	}
	p.h.refuseLogin(w, r, "", res, map[string]string{"method": passkeyMethod})
	return false
}

func (p *passkeyHost) Refuse(w http.ResponseWriter, r *http.Request, reason string) {
	res := p.h.app.AuthService.ExternalLoginFailedContext(r.Context(), "", "", "passkey_"+reason, resolveLoginClient(p.h.app, r))
	p.h.refuseLogin(w, r, "", res, map[string]string{"method": passkeyMethod, "passkeyReason": reason})
}

func (p *passkeyHost) Complete(w http.ResponseWriter, r *http.Request, userID string) {
	h, extra := p.h, map[string]string{"method": passkeyMethod}
	client := resolveLoginClient(h.app, r)
	if res := h.app.AuthService.ExternalAccountGateContext(r.Context(), "", userID, client); res != nil {
		h.refuseLogin(w, r, "", res, extra)
		return
	}
	result, err := h.app.AuthService.ExternalLoginSucceededContext(r.Context(), userID)
	if err != nil {
		h.app.Logger.Error("passkey sign-in: creating the session failed", "userId", userID, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	if !result.Success {
		h.refuseLogin(w, r, "", result, extra)
		return
	}
	// Without this row the session would count as password-only, so failing to write it ends the sign-in.
	if err := h.app.AuthService.MarkStrongSession(r.Context(), result.SessionID, passkeyMethod); err != nil {
		h.app.AuthService.DestroySessionContext(context.WithoutCancel(r.Context()), result.SessionID)
		h.app.Logger.Error("passkey sign-in failed", "userId", userID, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookie, Value: result.SessionID, Path: "/", HttpOnly: true,
		Secure: httpx.ShouldSetSecureCookie(r, h.app.Config), SameSite: http.SameSiteLaxMode, MaxAge: int(auth.SessionDuration.Seconds()),
	})
	h.afterSignIn(r, SignIn{UserID: result.User.ID, Username: result.User.Username, SessionID: result.SessionID, Client: client})
	h.app.AuditLog.LogWithUser(r, result.User.ID, result.User.Username, audit.Entry{
		Action: "login", EntityType: "user", EntityID: result.User.ID, EntityName: result.User.Username, Details: h.auditDetails(extra),
	})
	// The flat shape of the password login's answer. A forced password change stays pending for the next
	// password sign-in: it says nothing about the passkey.
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	writeFlatJSON(w, map[string]any{"user": result.User, "mustResetPassword": false, "mfaEnrollmentRequired": false})
}
