// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler serves the encryption key routes.
type Handler struct {
	app *router.AppDeps
	svc *Service
}

// NewHandler returns a Handler over svc.
func NewHandler(app *router.AppDeps, svc *Service) *Handler {
	return &Handler{app: app, svc: svc}
}

func (h *Handler) logger() *slog.Logger {
	if h.app != nil && h.app.Logger != nil {
		return h.app.Logger
	}
	return slog.Default()
}

func (h *Handler) audit(r *http.Request, e audit.Entry) {
	if h.app != nil && h.app.AuditLog != nil {
		h.app.AuditLog.Log(r, e)
	}
}

// refuse answers the refusals rotate and re-encrypt share, reporting whether it did.
func refuse(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, ErrPendingSwitch):
		response.ConflictCode(w, r, ErrEncryptionPendingSwitch)
	case errors.Is(err, encryption.ErrNoRing):
		response.ConflictCode(w, r, ErrEncryptionNoRing)
	case errors.Is(err, ErrRunActive):
		response.ConflictCode(w, r, ErrEncryptionRunActive)
	case errors.Is(err, ErrRotationRace):
		response.ConflictCode(w, r, ErrEncryptionRotationRace)
	default:
		return false
	}
	return true
}

// HandleStatus serves GET /api/encryption/status.
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Status(r.Context())
	if err != nil {
		h.logger().Error("reading the encryption status failed", "error", err)
		response.InternalErrorCause(w, r, ErrEncryptionStatusFailed, err)
		return
	}
	response.OK(w, st)
}

// HandleRotate serves POST /api/encryption/rotate. A committed rotation whose follow-up step failed
// still answers 200 with complete=false, so the operator never rotates twice for one request.
func (h *Handler) HandleRotate(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Rotate(r.Context())
	if res.Kid == "" && err != nil {
		if refuse(w, r, err) {
			return
		}
		h.logger().Error("rotating the data encryption key failed", "error", err)
		response.InternalErrorCause(w, r, ErrEncryptionRotateFailed, err)
		return
	}
	details := "data encryption key rotated; re-encryption started"
	if err != nil {
		h.logger().Warn("the data key rotated, but a step after the rotation failed; the 30 s reload and the next run catch up", "kid", res.Kid, "error", err)
		details = "data encryption key rotated; reloading the ring or starting the re-encryption failed and is retried"
	}
	h.audit(r, audit.Entry{Action: ActionRotate, Severity: "warning", EntityType: "encryption_key", EntityID: res.Kid, Details: details})
	response.OK(w, res)
}

// HandleReencrypt serves POST /api/encryption/reencrypt, which resumes or retries re-encryption.
func (h *Handler) HandleReencrypt(w http.ResponseWriter, r *http.Request) {
	run, err := h.svc.Reencrypt(r.Context())
	if err != nil {
		if refuse(w, r, err) {
			return
		}
		h.logger().Error("starting re-encryption failed", "error", err)
		response.InternalErrorCause(w, r, ErrEncryptionReencryptFailed, err)
		return
	}
	h.audit(r, audit.Entry{Action: ActionReencrypt, Severity: "warning", EntityType: "encryption_rekey_run", EntityID: run.ID,
		Details: "re-encryption run started by an operator"})
	response.OK(w, run)
}

// HandleSwitch serves POST /api/encryption/switch. It answers with the started job at once; the
// switch itself (backup, then ring) runs detached and reports through the status route.
func (h *Handler) HandleSwitch(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in SwitchInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	job, err := h.svc.Switch(r.Context(), user.ID, in)
	if err != nil {
		code := switchFailureCode(err)
		switch code {
		case ErrEncryptionBackupPassphraseRequired, ErrEncryptionBackupPassphraseInvalid:
			response.BadRequestCode(w, r, code)
		case ErrEncryptionNotPendingSwitch, ErrEncryptionAlreadySwitched, ErrEncryptionSwitchRunning, ErrEncryptionBackupUnavailable:
			response.ConflictCode(w, r, code)
		default:
			h.logger().Error("starting the switch to the key ring failed", "error", err)
			response.InternalErrorCause(w, r, code, fmt.Errorf("starting the switch: %w", err))
		}
		return
	}
	response.OK(w, job)
}
