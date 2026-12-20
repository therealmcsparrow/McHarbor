// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// ExpiredSecretName returns the name of the secret an expiry refusal is about, and whether err is
// one. The name is one the caller already referenced, never a value.
func ExpiredSecretName(err error) (string, bool) {
	var expired *SecretExpiredError
	if !errors.As(err, &expired) {
		return "", false
	}
	return expired.Name, true
}

// ExpiredViewer answers whether a person may view a secret, so an expiry refusal names the secret
// only to someone the vault would show it to. *Service satisfies it.
type ExpiredViewer interface {
	MayViewSecret(ctx context.Context, userID, secretID string) bool
}

// MayViewSecret reports whether userID may view secret id, role and folder grants included. Any
// lookup failure answers false, so a name is withheld rather than leaked.
func (s *Service) MayViewSecret(ctx context.Context, userID, secretID string) bool {
	if s == nil || userID == "" || secretID == "" {
		return false
	}
	sec, err := s.ByID(ctx, secretID)
	if err != nil {
		return false
	}
	return s.Authorize(ctx, AccessRequest{UserID: userID, Secret: sec, Action: ActionView}) == nil
}

// RespondExpired answers an expiry refusal with 409 and reports whether err was one. A caller who
// may view the secret gets code, whose message takes the secret's name as its one argument, and
// the name as data; anyone else, or a nil viewer, gets hiddenCode, which names no secret.
func RespondExpired(w http.ResponseWriter, r *http.Request, viewer ExpiredViewer, code, hiddenCode i18n.MsgCode, err error) bool {
	var expired *SecretExpiredError
	if !errors.As(err, &expired) {
		return false
	}
	lang := i18n.FromContext(r.Context())
	body := response.APIResponse{Success: false, RequestID: requestid.From(r.Context()), Version: response.EnvelopeVersion}
	if mayName(r, viewer, expired.ID) {
		body.Error = i18n.Tf(lang, code, expired.Name)
		body.Code = string(code)
		body.Data = map[string]string{"secret": expired.Name}
		body.Detail = response.DetailFor(r, err, body.Error)
	} else {
		body.Error = i18n.T(lang, hiddenCode)
		body.Code = string(hiddenCode)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	if encErr := json.NewEncoder(w).Encode(body); encErr != nil {
		slog.Debug("secrets: writing an expiry refusal failed", "error", encErr)
	}
	return true
}

// mayName reports whether the request's caller may see the expired secret's name.
func mayName(r *http.Request, viewer ExpiredViewer, secretID string) bool {
	return mayNameCtx(r.Context(), viewer, secretID)
}

// mayNameCtx is mayName for the caller ctx carries.
func mayNameCtx(ctx context.Context, viewer ExpiredViewer, secretID string) bool {
	if viewer == nil {
		return false
	}
	user := auth.UserFromContext(ctx)
	if user == nil {
		return false
	}
	return viewer.MayViewSecret(ctx, user.ID, secretID)
}

// ExpiredNameFor returns the expired secret's name when err is an expiry refusal and the caller in
// ctx may view that secret; expired reports an expiry refusal whether or not the name is given.
// A caller writing its own text (a test report step, a log line meant for the user) uses it so the
// name reaches only someone the vault would show it to.
func ExpiredNameFor(ctx context.Context, viewer ExpiredViewer, err error) (name string, expired bool) {
	var e *SecretExpiredError
	if !errors.As(err, &e) {
		return "", false
	}
	if mayNameCtx(ctx, viewer, e.ID) {
		return e.Name, true
	}
	return "", true
}
