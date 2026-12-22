// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// revealReasonMinLength is the floor on the mandatory reveal justification.
// Ten characters is not a security control — it is a speed bump that makes
// "x" impossible and forces a sentence, which is what makes the audit entry
// worth reading six months later.
const revealReasonMinLength = 10

// Handler owns request parsing, validation, auth, audit logging and response
// writing for the vault. No SQL lives here.
type Handler struct {
	app      *router.AppDeps
	service  *coresecrets.Service
	settings *SettingsStore
	// allowedOn answers a permission question the route gate did not settle (which reveal path,
	// whether a delete may be forced); sudo checks the step-up window. Both are seams for tests.
	allowedOn func(r *http.Request, envID string, perm rbac.Permission) (bool, error)
	sudo      func(r *http.Request) error
	// stackAllowed is the stack-level grant check the stacks routes use; a seam for tests.
	stackAllowed func(r *http.Request, envID, stack string, perm rbac.Permission) (bool, error)
	// approvals is the approvals engine a two-person policy needs; nil fails those closed.
	approvals coresecrets.ApprovalPort
}

// NewHandler builds the secrets handler and its service.
func NewHandler(app *router.AppDeps) *Handler {
	return &Handler{
		app:      app,
		service:  coresecrets.NewService(app.DB, app.Encryption, app.RBACService.DenyAware()),
		settings: NewSettingsStore(app.DB),
	}
}

// respondServiceError maps the service's sentinel errors onto HTTP statuses
// and i18n codes. Anything unrecognised is logged server-side and returned as
// a generic internal error — a raw err.Error() reaching a client is how
// schema details and file paths leak.
func (h *Handler) respondServiceError(w http.ResponseWriter, r *http.Request, op string, err error, fallback i18n.MsgCode) {
	switch {
	case errors.Is(err, coresecrets.ErrNotFound):
		response.NotFoundCode(w, r, ErrSecretNotFound)
	case errors.Is(err, coresecrets.ErrValueSealed):
		response.BadRequestCode(w, r, ErrSecretValueSealed)
	case errors.Is(err, coresecrets.ErrNameInvalid):
		response.BadRequestCode(w, r, ErrSecretNameInvalid)
	case errors.Is(err, coresecrets.ErrScopeInvalid), errors.Is(err, coresecrets.ErrKindInvalid):
		response.BadRequestCode(w, r, ErrSecretNameInvalid)
	case errors.Is(err, coresecrets.ErrDuplicate):
		response.ConflictCode(w, r, ErrSecretDuplicate)
	case errors.Is(err, coresecrets.ErrInUse):
		response.ConflictCode(w, r, ErrSecretInUse)
	case errors.Is(err, coresecrets.ErrSystemImmutable):
		response.ForbiddenCode(w, r, ErrSecretSystemImmutable)
	case errors.Is(err, coresecrets.ErrGlobalDenied):
		response.ForbiddenCode(w, r, ErrSecretGlobalDenied)
	case errors.Is(err, coresecrets.ErrVersionNotFound):
		response.NotFoundCode(w, r, ErrSecretNotFound)
	case errors.Is(err, coresecrets.ErrRateLimited):
		response.ErrCode(w, r, http.StatusTooManyRequests, ErrSecretRevealRateLimited)
	default:
		if respondFolderError(w, r, err) {
			return
		}
		h.app.Logger.Error("secrets: "+op+" failed", "error", err)
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// HandleList returns a page of secret metadata. Never values.
// GET /api/secrets
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	// The folder filter needs the caller; without one nothing would be hidden.
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	page, perPage := response.ParsePagination(r)

	q := r.URL.Query()
	filter := coresecrets.ListFilter{
		EnvironmentID: response.ParseEnvID(r),
		IncludeSystem: q.Get("includeSystem") == "true",
		Query:         strings.TrimSpace(q.Get("search")),
		Group:         strings.TrimSpace(q.Get("group")),
		Unused:        q.Get("unused") == "true",
		Folder:        strings.TrimSpace(q.Get("folder")),
		Tags:          q["tag"],
		Due:           strings.TrimSpace(q.Get("due")),
		ViewerID:      callerID(r),
		Lifecycle:     true,
	}
	switch filter.Due {
	case "", coresecrets.DueRotation, coresecrets.DueExpiring, coresecrets.DueExpired:
	default:
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}

	items, total, err := h.service.List(r.Context(), filter, page, perPage)
	if err != nil {
		h.respondServiceError(w, r, "list", err, ErrSecretListFailed)
		return
	}

	response.Paginated(w, items, int64(total), page, perPage)
}

// HandleGet returns one secret's metadata. Never its value.
// GET /api/secrets/{id}
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.loadSecret(w, r, "get", coresecrets.ActionView, ErrSecretListFailed)
	if !ok {
		return
	}
	full, err := h.service.WithLifecycle(r.Context(), sec)
	if err != nil {
		h.respondServiceError(w, r, "get", err, ErrSecretListFailed)
		return
	}
	response.OK(w, full)
}

// HandleReferences lists what uses a secret.
// GET /api/secrets/{id}/references
func (h *Handler) HandleReferences(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.loadSecret(w, r, "references", coresecrets.ActionView, ErrSecretListFailed); !ok {
		return
	}
	refs, err := h.service.References(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.respondServiceError(w, r, "references", err, ErrSecretListFailed)
		return
	}
	response.OK(w, refs)
}

// HandleVersions lists a secret's rotation history — metadata only.
// GET /api/secrets/{id}/versions
func (h *Handler) HandleVersions(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.loadSecret(w, r, "versions", coresecrets.ActionView, ErrSecretListFailed); !ok {
		return
	}
	versions, err := h.service.Versions(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.respondServiceError(w, r, "versions", err, ErrSecretListFailed)
		return
	}
	response.OK(w, versions)
}

// HandleCreate stores a new secret.
// POST /api/secrets
func (h *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	var req coresecrets.CreateRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	req.Name = strings.ToUpper(strings.TrimSpace(req.Name))
	req.Group = coresecrets.NormalizeGroup(req.Group)
	req.Kind = coresecrets.NormalizeKind(req.Kind)
	if err := coresecrets.ValidateName(req.Name); err != nil {
		response.BadRequestCause(w, r, ErrSecretNameInvalid, err)
		return
	}
	if req.Value == "" && !req.Generate {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}

	sec, generated, err := h.service.Create(r.Context(), user.ID, response.ParseEnvID(r), req)
	if err != nil {
		h.respondServiceError(w, r, "create", err, ErrSecretCreateFailed)
		return
	}

	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "create_secret",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    "scope=" + sec.Scope + " kind=" + sec.Kind + groupDetail(sec) + createLifecycleDetail(req),
	})

	// A generated value is shown once, in this response, so the common case
	// needs no elevation later. Everything else returns metadata only.
	if generated != "" {
		response.NoStore(w)
		response.Created(w, coresecrets.ValueResponse{Secret: sec, Value: generated})
		return
	}
	response.Created(w, sec)
}

// HandleRotate replaces a secret's value.
// PUT /api/secrets/{id}
func (h *Handler) HandleRotate(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	var req coresecrets.RotateRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if req.Value == "" && !req.Generate {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}

	if _, ok := h.loadSecret(w, r, "rotate", coresecrets.ActionManage, ErrSecretRotateFailed); !ok {
		return
	}
	id := chi.URLParam(r, "id")
	sec, generated, err := h.service.Rotate(r.Context(), user.ID, response.ParseEnvID(r), id, req)
	if err != nil {
		h.respondServiceError(w, r, "rotate", err, ErrSecretRotateFailed)
		return
	}

	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "rotate_secret",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    "version=" + strconv.Itoa(sec.Version),
	})

	// Nothing that is already running has picked this up yet, and it will not
	// until something recreates it. A secret that opted into propagating its
	// own rotations gets that done here, in the background.
	h.autoApply(r.Context(), sec)

	if generated != "" {
		response.NoStore(w)
		response.OK(w, coresecrets.ValueResponse{Secret: sec, Value: generated})
		return
	}
	response.OK(w, sec)
}

// HandlePatch updates a secret's metadata.
// PATCH /api/secrets/{id}
func (h *Handler) HandlePatch(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	var req coresecrets.PatchRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}

	before, ok := h.loadSecret(w, r, "patch", coresecrets.ActionManage, ErrSecretCreateFailed)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	sec, err := h.service.Patch(r.Context(), user.ID, response.ParseEnvID(r), id, req)
	if errors.Is(err, coresecrets.ErrLinkedScopeChange) {
		h.respondLinked(w, r, id, ErrSecretLinkedScope, "patch", ErrSecretCreateFailed)
		return
	}
	if err != nil {
		h.respondServiceError(w, r, "patch", err, ErrSecretCreateFailed)
		return
	}

	details := "scope=" + sec.Scope + " kind=" + sec.Kind + groupDetail(sec)
	if groupDetail(before) != groupDetail(sec) {
		details += " moved_from=" + strings.TrimPrefix(groupDetail(before), " group=")
	}
	if changed := req.Lifecycle().Changed(); len(changed) > 0 {
		details += " lifecycle=" + strings.Join(changed, ",")
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "update_secret",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    details,
	})
	h.auditMoveWidened(r, sec.ID, sec.Name, sec.MoveWidened)

	full, err := h.service.WithLifecycle(r.Context(), sec)
	if err != nil {
		h.respondServiceError(w, r, "patch", err, ErrSecretCreateFailed)
		return
	}
	response.OK(w, full)
}

// HandleRollback restores a historical value as the current one. It does not
// display the restored value.
// POST /api/secrets/{id}/rollback
func (h *Handler) HandleRollback(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	var req coresecrets.RollbackRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if req.Version <= 0 {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}

	if _, ok := h.loadSecret(w, r, "rollback", coresecrets.ActionManage, ErrSecretRollbackFailed); !ok {
		return
	}
	id := chi.URLParam(r, "id")
	sec, err := h.service.Rollback(r.Context(), user.ID, response.ParseEnvID(r), id, req.Version)
	if err != nil {
		h.respondServiceError(w, r, "rollback", err, ErrSecretRollbackFailed)
		return
	}

	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "rollback_secret",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    "restored=" + strconv.Itoa(req.Version),
	})

	// A rollback is a rotation that happens to restore an old value, so it
	// leaves everything running exactly as stale as a rotation does.
	h.autoApply(r.Context(), sec)

	response.OK(w, sec)
}

// HandleDelete removes a secret.
// DELETE /api/secrets/{id}[?force=true]
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	id := chi.URLParam(r, "id")
	sec, ok := h.loadSecret(w, r, "delete", coresecrets.ActionManage, ErrSecretDeleteFailed)
	if !ok {
		return
	}

	// Forcing past a live reference is an administrator's call: secrets.manage_global, held
	// installation-wide, decides it. Without it the force flag cannot break anything that runs.
	canForce, err := h.allowed(r, "", rbac.PermSecretsManageGlobal)
	if err != nil {
		h.respondServiceError(w, r, "delete", err, ErrSecretDeleteFailed)
		return
	}
	force := r.URL.Query().Get("force") == "true"
	outcome, err := h.service.DeleteChecked(r.Context(), h.app.SecretAppliers, id, force && canForce)
	if err != nil {
		var live *coresecrets.LiveReferencesError
		switch {
		case errors.Is(err, coresecrets.ErrLinkedInUse):
			h.respondLinkedInUse(w, r, id)
		case errors.As(err, &live) && force:
			h.app.AuditLog.Log(r, audit.Entry{
				Action:     "delete_secret_denied",
				Severity:   "warning",
				EntityType: "secret",
				EntityID:   sec.ID,
				EntityName: sec.Name,
				Details:    "reason=force_needs_manage_global live=" + strconv.Itoa(len(live.Live)),
			})
			response.ForbiddenCode(w, r, ErrSecretForceDenied)
		case errors.As(err, &live):
			response.ErrCodeWithData(w, r, http.StatusConflict, ErrSecretLiveInUse,
				map[string]any{"usedBy": live.Live, "canForce": canForce})
		default:
			h.respondServiceError(w, r, "delete", err, ErrSecretDeleteFailed)
		}
		return
	}

	entry := audit.Entry{
		Action:     "delete_secret",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		// forced records whether the force actually carried the delete past a live reference, not
		// merely that the caller asked for it.
		Details: "scope=" + sec.Scope + " forced=" + strconv.FormatBool(len(outcome.Broken) > 0) +
			" pruned=" + strconv.Itoa(outcome.Pruned),
	}
	if len(outcome.Broken) > 0 {
		entry.Severity = "warning"
		entry.Details += " broken=" + brokenReferences(outcome.Broken)
	}
	h.app.AuditLog.Log(r, entry)

	response.OKMsg(w, r, MsgSecretDeleted)
}

// brokenReferences renders the live references a forced delete broke as type:name[@env] pairs,
// so the warning audit row lists every one of them.
func brokenReferences(broken []coresecrets.ImpactResource) string {
	parts := make([]string, 0, len(broken))
	for _, res := range broken {
		part := res.ResourceType + ":" + res.ResourceName
		if res.EnvironmentID != nil && *res.EnvironmentID != "" {
			part += "@" + *res.EnvironmentID
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ",")
}

// allowed asks the permission question through the test seam when one is set.
func (h *Handler) allowed(r *http.Request, envID string, perm rbac.Permission) (bool, error) {
	if h.allowedOn != nil {
		return h.allowedOn(r, envID, perm)
	}
	if h.app == nil || h.app.RBACService == nil {
		return false, nil
	}
	return h.app.RBACService.AllowedOn(r, envID, perm)
}

// allowedOnStack asks the stack-level question RequireStackPermission asks, so a user granted one
// stack (and not the whole environment) passes for that stack.
func (h *Handler) allowedOnStack(r *http.Request, envID, stack string, perm rbac.Permission) (bool, error) {
	if h.stackAllowed != nil {
		return h.stackAllowed(r, envID, stack, perm)
	}
	user := auth.UserFromContext(r.Context())
	if user == nil || h.app == nil || h.app.RBACService == nil {
		return false, nil
	}
	if user.ID == "system" {
		return true, nil
	}
	return h.app.RBACService.HasStackPermissionUnlessDenied(r.Context(), user.ID, envID, stack, perm)
}

// checkSudo runs the step-up check through the test seam when one is set.
func (h *Handler) checkSudo(r *http.Request) error {
	if h.sudo != nil {
		return h.sudo(r)
	}
	return h.requireSudo(r)
}

// respondLinkedInUse answers a refused delete with the fields that still link
// the secret, so the operator can unlink them; the rows carry names, never values.
func (h *Handler) respondLinkedInUse(w http.ResponseWriter, r *http.Request, id string) {
	h.respondLinked(w, r, id, ErrSecretLinkedInUse, "delete", ErrSecretDeleteFailed)
}

// respondLinked answers a change a credential-field link blocks with code and the
// fields that link the secret, so the operator knows where to unlink it.
func (h *Handler) respondLinked(w http.ResponseWriter, r *http.Request, id string, code i18n.MsgCode, op string, fallback i18n.MsgCode) {
	usedBy, err := h.service.LinkReferences(r.Context(), id)
	if err != nil {
		h.respondServiceError(w, r, op, err, fallback)
		return
	}
	response.ErrCodeWithData(w, r, http.StatusConflict, code, map[string]any{"usedBy": usedBy})
}

// HandleGenerate mints a value without storing it, so a client can show the
// user a strong password before deciding to keep it.
// POST /api/secrets/generate
func (h *Handler) HandleGenerate(w http.ResponseWriter, r *http.Request) {
	var req coresecrets.GenerateRequest
	// An empty body is fine here — it means "use the default length".
	if err := response.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}

	value, err := coresecrets.GenerateValue(req.Length)
	if err != nil {
		h.app.Logger.Error("secrets: generate failed", "error", err)
		response.InternalErrorCause(w, r, ErrSecretGenerateFailed, err)
		return
	}

	response.NoStore(w)
	response.OK(w, coresecrets.ValueResponse{Value: value})
}

// HandleReveal returns a secret's plaintext value.
//
// This is the one endpoint in the system that hands back a stored credential,
// and the order of operations below is the whole of its defensibility:
//
//  1. POST, not GET — a GET lands in browser history, proxy access logs and
//     referrer headers, and is reachable by CSRF-able navigation.
//  2. The route gate is `secrets.reveal`, which is in no role preset, so
//     reaching this handler at all means an approver granted a time-bounded
//     elevation. `core/rbac/rbac.go` deliberately does not apply elevations on
//     the API-key path, so this is unreachable by an API key.
//  3. A reason of at least ten characters, recorded verbatim.
//  4. A per-user hourly rate limit.
//  5. The audit entry is written **before** the value is read, so a crash or
//     a dropped connection mid-response cannot produce an unlogged disclosure.
//  6. `Cache-Control: no-store`.
//
// POST /api/secrets/{id}/reveal
func (h *Handler) HandleReveal(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}

	var req coresecrets.RevealRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if len([]rune(reason)) < revealReasonMinLength {
		response.BadRequestCode(w, r, ErrSecretRevealReason)
		return
	}

	id := chi.URLParam(r, "id")
	sec, ok := h.loadSecret(w, r, "reveal", coresecrets.ActionView, ErrSecretRevealFailed)
	if !ok {
		return
	}

	if err := h.service.RevealRateLimit(r.Context(), user.ID); err != nil {
		h.respondServiceError(w, r, "reveal rate limit", err, ErrSecretRevealFailed)
		return
	}

	path, ok := h.revealPath(w, r, sec)
	if !ok {
		return
	}
	// The role half is settled (an elevation, or solo reveal); the folder must grant reveal too.
	if !h.permitted(w, r, sec, coresecrets.ActionReveal, ErrSecretRevealFailed) {
		return
	}

	// Both, not either. The permission (via an approved elevation) says an
	// approver agreed this person may reveal; the sudo window says the person
	// at the keyboard right now is that person. An elevation alone does not
	// survive a stolen session cookie, and a sudo window alone would let
	// anyone with a password read the vault. §5.9 B.
	if err := h.checkSudo(r); err != nil {
		h.app.AuditLog.Log(r, audit.Entry{
			Action:     "reveal_secret_denied",
			Severity:   "warning",
			EntityType: "secret",
			EntityID:   sec.ID,
			EntityName: sec.Name,
			Details:    "reason=no_step_up",
		})
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		return
	}

	// The secret's own policy: never refuses everyone, two-person spends one approved request.
	revealCtx, approval, ok := h.revealPolicy(w, r, sec, user.ID, req.ApprovalID)
	if !ok {
		return
	}
	r = r.WithContext(revealCtx) //nolint:contextcheck // revealCtx is r.Context() plus the spent approval Reveal re-checks

	// Step 5. Nothing below this line may run before the audit row exists.
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     coresecrets.RevealAuditAction,
		Severity:   "warning",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    "scope=" + sec.Scope + " path=" + path + approval + " reason=" + reason,
	})

	value, err := h.service.Reveal(r.Context(), id) //nolint:contextcheck // r carries revealCtx, set above from r.Context()
	if err != nil {
		if !respondPolicyError(w, r, err) {
			h.respondServiceError(w, r, "reveal", err, ErrSecretRevealFailed)
		}
		return
	}

	h.app.Logger.Warn("secret revealed",
		"secret", sec.Name, "secret_id", sec.ID, "user", user.Username)

	// Detection beats prevention here, and the volume is naturally low — the
	// rate limit caps it at ten an hour per user. Best-effort: a notification
	// that could not be written must not fail a disclosure that has already
	// been audited.
	h.notifyAdministrators(r, user.Username, sec)

	response.NoStore(w)
	response.OK(w, coresecrets.ValueResponse{Value: value})
}

// requireSudo checks the caller's session for a live step-up window.
//
// The session id is the cookie value, never a parameter, so there is nothing
// here for a caller to spoof.
func (h *Handler) requireSudo(r *http.Request) error {
	return requireSudoWindow(r, h.app.AuthService, h.app.Logger)
}

// requireSudoWindow is the step-up check the reveal handler and the sealed-mount port share;
// a nil auth service means auth is not wired (tests), which passes.
func requireSudoWindow(r *http.Request, authSvc *auth.Service, logger *slog.Logger) error {
	if authSvc == nil {
		return nil
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if err != nil || cookie.Value == "" {
		return auth.ErrSudoRequired
	}
	ok, err := authSvc.HasSudoWindow(r.Context(), cookie.Value, auth.SudoScopeSecretsReveal)
	if err != nil {
		logger.Error("secrets: checking step-up window failed", "error", err)
		return auth.ErrSudoRequired
	}
	if !ok {
		return auth.ErrSudoRequired
	}
	return nil
}

// notifyAdministrators writes an in-app notification for every reveal.
//
// A disclosure that nobody notices is the shape that matters: a permission
// holder quietly reading the vault looks exactly like legitimate use in every
// metric except "somebody saw it happen".
func (h *Handler) notifyAdministrators(r *http.Request, username string, sec *coresecrets.Secret) {
	if err := h.service.NotifyReveal(r.Context(), username, sec); err != nil {
		h.app.Logger.Warn("secrets: notifying administrators of a reveal failed", "error", err)
	}
}

// groupDetail renders a secret's group for an audit entry, or nothing when it
// has none — an empty "group=" in every pre-grouping entry would be noise.
func groupDetail(sec *coresecrets.Secret) string {
	if sec == nil || sec.Group == nil || *sec.Group == "" {
		return ""
	}
	return " group=" + *sec.Group
}

// secretEnvironment resolves the environment of the secret a /secrets/{id}
// route addresses, for rbac.PinEnvToResource.
func (h *Handler) secretEnvironment(r *http.Request) (string, bool, error) {
	envID, found, err := h.service.EnvironmentOf(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.app.Logger.Error("secrets: resolving the secret's environment", "error", err)
	}
	return envID, found, err
}
