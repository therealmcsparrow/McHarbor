// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

// maxUnsealBody caps an unseal request; a passphrase is at most 1 KiB.
const maxUnsealBody = 4 << 10

// Handler serves the seal routes.
type Handler struct {
	app *router.AppDeps
	svc *Service
	// stepUp is a test seam; nil checks the session's step-up window for seal.manage.
	stepUp func(r *http.Request) bool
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

func (h *Handler) stepUpWindow(r *http.Request) bool {
	if h.stepUp != nil {
		return h.stepUp(r)
	}
	if h.app == nil || h.app.AuthService == nil {
		return false
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	ok, err := h.app.AuthService.HasSudoWindow(r.Context(), cookie.Value, core.SudoScopeManage)
	if err != nil {
		h.logger().Error("checking the seal step-up window failed", "error", err)
		return false
	}
	return ok
}

// manageCaller returns the signed-in user after the step-up check, or answers the refusal itself.
func (h *Handler) manageCaller(w http.ResponseWriter, r *http.Request) (*auth.User, bool) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return nil, false
	}
	if !h.stepUpWindow(r) {
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return nil, false
	}
	return user, true
}

func retryAfter(w http.ResponseWriter, until time.Time) {
	secs := int(math.Ceil(time.Until(until).Seconds()))
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
}

// lockData is the body a lockout refusal carries, so the unseal page can count down.
type lockData struct {
	LockedUntil string `json:"lockedUntil"`
}

// refuse maps a service error to its response; it audits a wrong credential and the start of a lockout.
func (h *Handler) refuse(w http.ResponseWriter, r *http.Request, method string, err error) {
	var fail *failure
	var locked *lockedError
	var needed *previousNeededError
	switch {
	case errors.As(err, &fail):
		h.audit(r, audit.Entry{Action: core.ActionUnsealFailed, Severity: "warning", EntityType: "seal_node",
			EntityID: h.svc.ctl().NodeID(), Details: "a " + methodLabel(method) + " did not open the seal"})
		if fail.LockStarted {
			h.audit(r, audit.Entry{Action: core.ActionLocked, Severity: "error", EntityType: "seal_node",
				EntityID: h.svc.ctl().NodeID(), Details: "repeated failed seal credentials started a lockout"})
		}
		if !fail.Until.IsZero() && fail.Until.After(time.Now()) {
			response.BadRequestCodeWithData(w, r, core.ErrBadCredential, lockData{LockedUntil: fail.Until.UTC().Format(time.RFC3339)})
			return
		}
		response.BadRequestCode(w, r, core.ErrBadCredential)
	case errors.Is(err, errBadCredential):
		response.BadRequestCode(w, r, core.ErrBadCredential)
	case errors.As(err, &locked):
		retryAfter(w, locked.Until)
		response.ErrCodeWithData(w, r, http.StatusTooManyRequests, core.ErrLocked, lockData{LockedUntil: locked.Until.UTC().Format(time.RFC3339)})
	case errors.Is(err, errBusy):
		w.Header().Set("Retry-After", "5")
		response.ErrCode(w, r, http.StatusTooManyRequests, core.ErrBusy)
	case errors.Is(err, errDemo):
		response.ForbiddenCode(w, r, core.ErrDemoMode)
	case errors.Is(err, errResetDisallowed):
		response.ForbiddenCode(w, r, core.ErrResetDisallowed)
	case errors.Is(err, errNotEnabled):
		response.ConflictCode(w, r, core.ErrNotEnabled)
	case errors.Is(err, errAlreadyEnabled):
		response.ConflictCode(w, r, core.ErrAlreadyEnabled)
	case errors.Is(err, errAlreadyUnsealed):
		response.ConflictCode(w, r, core.ErrAlreadyUnsealed)
	case errors.As(err, &needed):
		response.ErrCodeWithData(w, r, http.StatusConflict, core.ErrPreviousNeeded, needed.Report)
	case errors.Is(err, errPreviousNotLoaded):
		response.ConflictCode(w, r, core.ErrPreviousNotLoaded)
	case errors.Is(err, errRingNotLoaded):
		response.ConflictCode(w, r, core.ErrRingNotLoaded)
	case errors.Is(err, core.ErrSealChanged):
		response.ConflictCode(w, r, core.ErrChangedElsewhere)
	case errors.Is(err, errRunActive):
		response.ConflictCode(w, r, core.ErrRunActive)
	case errors.Is(err, errClusterUnsupported):
		response.ConflictCode(w, r, core.ErrClusterUnsupported)
	case errors.Is(err, errKeyMaterialConfigured):
		response.ConflictCode(w, r, core.ErrKeyMaterialConfigured)
	case errors.Is(err, errConfirmRequired):
		response.BadRequestCode(w, r, core.ErrConfirmRequired)
	case errors.Is(err, errInvalidSetting):
		response.BadRequestCode(w, r, core.ErrInvalidSetting)
	case errors.Is(err, errNoCredential):
		response.BadRequestCode(w, r, core.ErrBadCredential)
	case errors.Is(err, core.ErrMalformedShare):
		response.BadRequestCode(w, r, core.ErrShareMalformed)
	case errors.Is(err, core.ErrShareChecksum):
		response.BadRequestCode(w, r, core.ErrShareTypo)
	case errors.Is(err, errShareStale):
		response.BadRequestCode(w, r, core.ErrShareStale)
	case errors.Is(err, errShareDuplicate):
		response.ConflictCode(w, r, core.ErrShareDuplicate)
	case errors.Is(err, core.ErrShareLimits):
		response.BadRequestCode(w, r, core.ErrShareCounts)
	case errors.Is(err, errWrongMode):
		response.ConflictCode(w, r, core.ErrWrongMode)
	case errors.Is(err, errSessionActive):
		response.ConflictCode(w, r, core.ErrSessionActive)
	case errors.Is(err, errNoSession):
		response.ConflictCode(w, r, core.ErrNoSession)
	case errors.Is(err, errPairing):
		response.BadRequestCode(w, r, core.ErrPairingCode)
	case errors.Is(err, errNoPeer):
		response.NotFoundCode(w, r, core.ErrNoSealedNode)
	case errors.Is(err, errAutoKeyLimit):
		response.BadRequestCode(w, r, core.ErrAutoKeyLimit)
	case errors.Is(err, errAutoKeyNotFound):
		response.NotFoundCode(w, r, core.ErrAutoKeyNotFound)
	case errors.Is(err, core.ErrPassphraseTooShort):
		response.BadRequestCode(w, r, core.ErrPassphraseShort)
	case errors.Is(err, core.ErrPassphraseTooLong):
		response.BadRequestCode(w, r, core.ErrPassphraseLong)
	case errors.Is(err, core.ErrPassphraseInvalid):
		response.BadRequestCode(w, r, core.ErrPassphraseBad)
	case errors.Is(err, core.ErrMalformedRecoveryKey):
		response.BadRequestCode(w, r, core.ErrRecoveryMalformed)
	case errors.Is(err, core.ErrRecoveryKeyChecksum):
		response.BadRequestCode(w, r, core.ErrRecoveryChecksum)
	case errors.Is(err, core.ErrRingRefused):
		h.logger().Error("the key ring did not open after unsealing; the node sealed again", "error", err)
		response.InternalErrorCause(w, r, core.ErrRingMismatch, err)
	case core.Refuse(w, r, err):
	default:
		h.logger().Error("a vault seal operation failed", "error", err)
		response.InternalErrorCause(w, r, core.ErrFailed, err)
	}
}

func methodLabel(method string) string {
	switch method {
	case MethodRecovery:
		return "recovery key"
	case MethodShares:
		return "quorum of shares"
	case methodOneShare:
		return "share"
	default:
		return "passphrase"
	}
}

// HandleStatus serves GET /api/seal/status, the pre-auth state for the unseal page and the banner.
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Status(r.Context())
	if err != nil {
		h.logger().Error("reading the seal status failed", "error", err)
		response.InternalErrorCause(w, r, core.ErrStatusFailed, err)
		return
	}
	response.NoStore(w)
	response.OK(w, st)
}

// NodeState is the node's seal state after an unseal or a seal.
type NodeState struct {
	State string `json:"state"`
	// Shares is the progress after an accepted share that did not complete the quorum yet.
	Shares *ShareProgress `json:"shares,omitempty"`
}

// UnsealInput is one attempt to open the seal: a passphrase, the recovery key, or one holder's share.
type UnsealInput struct { //nolint:revive // the name is the API schema's, and Input alone would say nothing there
	Passphrase  string `json:"passphrase,omitempty"`
	RecoveryKey string `json:"recoveryKey,omitempty"`
	Share       string `json:"share,omitempty"`
}

// HandleUnseal serves POST /api/seal/unseal: pre-auth, rate limited, the credential is the proof.
func (h *Handler) HandleUnseal(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUnsealBody)
	var in UnsealInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if in.Share != "" {
		h.submitShare(w, r, in.Share)
		return
	}
	res, err := h.svc.Unseal(r.Context(), Credential{Passphrase: in.Passphrase, RecoveryKey: in.RecoveryKey})
	if err != nil {
		h.refuse(w, r, res.Method, err)
		return
	}
	h.audit(r, audit.Entry{Action: core.ActionUnsealed, Severity: "warning", EntityType: "seal_node",
		EntityID: h.svc.ctl().NodeID(), Details: "unsealed with a " + methodLabel(res.Method) + " (envelope " + res.EnvelopeID + ")"})
	response.OK(w, NodeState{State: string(h.svc.ctl().State())})
}

func (h *Handler) submitShare(w http.ResponseWriter, r *http.Request, text string) {
	res, err := h.svc.SubmitShare(r.Context(), text)
	if res.Index > 0 {
		h.audit(r, audit.Entry{Action: core.ActionShareAccepted, Severity: "warning", EntityType: "seal_node", EntityID: h.svc.ctl().NodeID(),
			Details: fmt.Sprintf("share %d accepted, %d of %d (%s)", res.Index, res.Progress.Have, res.Progress.Need, res.Progress.Purpose)})
	}
	if err != nil {
		h.refuse(w, r, methodOneShare, err)
		return
	}
	if res.Unsealed {
		h.audit(r, audit.Entry{Action: core.ActionUnsealed, Severity: "warning", EntityType: "seal_node", EntityID: h.svc.ctl().NodeID(),
			Details: "unsealed with a quorum of shares (envelope " + res.Opened.EnvelopeID + ")"})
	}
	response.OK(w, NodeState{State: string(h.svc.ctl().State()), Shares: &res.Progress})
}

// methodOneShare labels a refused share in the audit trail.
const methodOneShare = "share"

// HandleAdminUnseal serves POST /api/seal/unseal/admin: a signed-in user with seal.manage unseals
// past the anonymous lockout (password sign-in works while sealed); rate limited per user, audited.
func (h *Handler) HandleAdminUnseal(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUnsealBody)
	var in Credential
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.AdminUnseal(r.Context(), in)
	if err != nil {
		h.refuse(w, r, res.Method, err)
		return
	}
	h.audit(r, audit.Entry{Action: core.ActionUnsealedByAdmin, Severity: "warning", EntityType: "seal_node",
		EntityID: h.svc.ctl().NodeID(), Details: "unsealed by " + user.Username + " with a " + methodLabel(res.Method) + " (envelope " + res.EnvelopeID + ")"})
	response.OK(w, NodeState{State: string(h.svc.ctl().State())})
}

// HandleConfig serves GET /api/seal/config for the settings panel.
func (h *Handler) HandleConfig(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Config(r.Context())
	if err != nil {
		h.logger().Error("reading the seal configuration failed", "error", err)
		response.InternalErrorCause(w, r, core.ErrStatusFailed, err)
		return
	}
	response.OK(w, v)
}

// HandleEnable serves POST /api/seal/enable; the recovery key in the answer is shown once.
func (h *Handler) HandleEnable(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in EnableInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.Enable(r.Context(), user.ID, in)
	if err != nil {
		h.refuse(w, r, MethodPassphrase, err)
		return
	}
	response.NoStore(w)
	h.audit(r, audit.Entry{Action: core.ActionEnabled, Severity: "warning", EntityType: "seal", EntityID: core.ConfigRowID,
		Details: fmt.Sprintf("vault seal turned on (%s, recovery key %t, key file removed %t)", openersLabel(in.Openers), res.RecoveryKey != "", res.KeyFileRemoved)})
	response.OK(w, res)
}

// HandleDisable serves POST /api/seal/disable; on a shared database the master is returned once.
func (h *Handler) HandleDisable(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in DisableInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.Disable(r.Context(), user.ID, in)
	if err != nil {
		h.refuse(w, r, methodOf(in.Credential), err)
		return
	}
	response.NoStore(w)
	h.audit(r, audit.Entry{Action: core.ActionDisabled, Severity: "warning", EntityType: "seal", EntityID: core.ConfigRowID,
		Details: fmt.Sprintf("vault seal turned off; master key shown once for a shared database: %t", res.MasterKey != "")})
	response.OK(w, res)
}

func methodOf(c Credential) string {
	if c.SessionID != "" {
		return MethodShares
	}
	if c.RecoveryKey != "" {
		return MethodRecovery
	}
	return MethodPassphrase
}

// HandlePassphrase serves POST /api/seal/passphrase.
func (h *Handler) HandlePassphrase(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in PassphraseInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.svc.ChangePassphrase(r.Context(), user.ID, in); err != nil {
		h.refuse(w, r, methodOf(in.Credential), err)
		return
	}
	h.audit(r, audit.Entry{Action: core.ActionPassphraseChanged, Severity: "warning", EntityType: "seal", EntityID: core.ConfigRowID,
		Details: "seal passphrase changed"})
	response.OK(w, nil)
}

// HandleSealNow serves POST /api/seal/seal.
func (h *Handler) HandleSealNow(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.manageCaller(w, r); !ok {
		return
	}
	if err := h.svc.SealNow(r.Context()); err != nil {
		h.refuse(w, r, "", err)
		return
	}
	h.audit(r, audit.Entry{Action: core.ActionSealed, Severity: "warning", EntityType: "seal_node", EntityID: h.svc.ctl().NodeID(),
		Details: "sealed by an operator"})
	response.OK(w, NodeState{State: string(h.svc.ctl().State())})
}

// HandleReset serves POST /api/seal/credentials/reset; the new recovery key is shown once.
func (h *Handler) HandleReset(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in ResetInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.ResetCredentials(r.Context(), user.ID, user.Username, in)
	if err != nil {
		h.refuse(w, r, "", err)
		return
	}
	response.NoStore(w)
	h.audit(r, audit.Entry{Action: core.ActionCredentialsReset, Severity: "error", EntityType: "seal", EntityID: core.ConfigRowID,
		Details: "seal passphrase and recovery key reissued without the old passphrase"})
	response.OK(w, res)
}

// HandleSettings serves PUT /api/seal/settings.
func (h *Handler) HandleSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := h.manageCaller(w, r)
	if !ok {
		return
	}
	var in SettingsInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	out, err := h.svc.UpdateSettings(r.Context(), user.ID, in)
	if err != nil {
		h.refuse(w, r, methodOf(in.Credential), err)
		return
	}
	h.audit(r, audit.Entry{Action: core.ActionSettingsChanged, Severity: "warning", EntityType: "seal", EntityID: core.ConfigRowID,
		Details: fmt.Sprintf("peer_handover=%s reset_without_passphrase=%s", out.PeerHandover, out.ResetWithoutPassphrase)})
	response.OK(w, out)
}
