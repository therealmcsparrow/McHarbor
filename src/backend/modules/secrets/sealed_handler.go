// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Audit actions of the sealed routes. Rows carry owners, paths and key ids, never content or a passphrase.
const (
	auditSealedView           = "secret_mount_view"
	auditSealedViewDenied     = "secret_mount_view_denied"
	auditBackupKeySet         = "secret_backup_key_set"
	auditBackupKeyDenied      = "secret_backup_key_denied"
	auditSealedStorageChanged = "sealed_storage_mode_changed"
	auditSealedStorageDenied  = "sealed_storage_denied"
)

// sealedViewsPerHour caps each user's sealed views (listings and reads) in a rolling hour, counted
// from the audit trail as the vault reveal counts its own.
const sealedViewsPerHour = 30

// backupPassphraseMinRunes is the floor on a backup passphrase; it seals every backup, so a short
// one is refused outright.
const backupPassphraseMinRunes = 12

// backupKeyIDPattern keeps a key id printable in an archive header and a log line.
var backupKeyIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// BackupKeyRequest sets a new backup passphrase; an empty KeyID gets a generated one.
type BackupKeyRequest struct {
	KeyID      string `json:"keyId,omitempty"`
	Passphrase string `json:"passphrase"`
}

// SealedStorageRequest chooses where an environment keeps its sealed volumes.
type SealedStorageRequest struct {
	Mode string `json:"mode"`
	Root string `json:"root,omitempty"`
}

// SealedStorageState is an environment's sealed storage as the panel shows it, with whether the
// TPM opt-in can be offered there and, when not, why. VerifiedState is the monitor's outage signal
// (ok or unavailable); Verification is the last setup check; AgentSetup says a native agent can
// run the setup here.
type SealedStorageState struct {
	EnvID             string              `json:"envId"`
	Mode              string              `json:"mode"`
	Root              string              `json:"root"`
	VerifiedState     string              `json:"verifiedState"`
	VerifiedAt        string              `json:"verifiedAt"`
	TPMSupported      bool                `json:"tpmSupported"`
	UnsupportedReason string              `json:"unsupportedReason,omitempty"`
	AgentSetup        bool                `json:"agentSetup"`
	DefaultRoot       string              `json:"defaultRoot"`
	Verification      *SealedVerification `json:"verification,omitempty"`
}

// sealedHandler serves the sealed view, backup-key and sealed-storage routes. docker, allowed,
// sudo, agent and checkRoot are seams so a test can answer them without a daemon, roles, a
// session or a native agent.
type sealedHandler struct {
	app     *router.AppDeps
	store   *sealedStore
	docker  func(ctx context.Context, envID string) (sealedDocker, error)
	allowed func(r *http.Request, envID string, perm rbac.Permission) (bool, error)
	sudo    func(r *http.Request) error
	// agent returns envID's native agent when it serves sealed storage, else nil.
	agent func(ctx context.Context, envID string) sealedAgent
	// checkRoot looks for the sealed root's marker through a helper container.
	checkRoot func(ctx context.Context, envID, root string) error
	// setups admits one agent setup per environment at a time.
	setups *setupFlights
}

func newSealedHandler(app *router.AppDeps) *sealedHandler {
	h := &sealedHandler{
		app:   app,
		store: newSealedStore(app.DB, app.Encryption),
		docker: func(ctx context.Context, envID string) (sealedDocker, error) {
			if app.DockerPool == nil {
				return nil, errors.New("no docker pool")
			}
			c, err := app.DockerPool.GetContext(ctx, envID)
			if err != nil {
				return nil, fmt.Errorf("docker connection failed: %w", err)
			}
			return c, nil
		},
		allowed: func(r *http.Request, envID string, perm rbac.Permission) (bool, error) {
			if app.RBACService == nil {
				return false, nil
			}
			return app.RBACService.AllowedOn(r, envID, perm)
		},
		sudo: func(r *http.Request) error { return requireSudoWindow(r, app.AuthService, app.Logger) },
	}
	h.agent = nativeSealedAgent(h.store, app.AgentPool, h.logError)
	h.checkRoot = dockerMarkerProbe(app.DockerPool)
	h.setups = &setupFlights{}
	return h
}

func (h *sealedHandler) logError(msg string, err error) {
	if h.app.Logger != nil {
		h.app.Logger.Error("secrets: "+msg, "error", err)
	}
}

// authorize runs AuthorizeSealed and, on refusal, writes the denied audit row and the response;
// envID is empty for the two global keys.
func (h *sealedHandler) authorize(w http.ResponseWriter, r *http.Request, envID string, perm rbac.Permission, denied audit.Entry) bool {
	err := AuthorizeSealed(r, envID, perm, h.allowed, h.sudo)
	if err == nil {
		return true
	}
	reason := "error"
	switch {
	case rbac.APIKeyFromContext(r.Context()) != nil:
		reason = "api_key"
	case errors.Is(err, auth.ErrSudoRequired):
		reason = "no_step_up"
	case errors.Is(err, sealedsecrets.ErrForbidden):
		reason = "forbidden"
	}
	denied.Severity = "warning"
	denied.Details = strings.TrimSpace(denied.Details + " reason=" + reason)
	h.app.AuditLog.Log(r, denied)
	switch {
	case errors.Is(err, auth.ErrSudoRequired):
		response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
	case errors.Is(err, sealedsecrets.ErrForbidden):
		response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
	default:
		h.logError("authorizing a sealed route failed", err)
		response.InternalErrorCode(w, r, i18n.ErrInternalServer)
	}
	return false
}

// authorizeStatus is the check of the two status GETs, which return metadata only (key id,
// setter, mode, verified state): the permission, without a step-up window, and API keys may
// read them so the CLI can show status. Anything that reveals content or changes state uses authorize.
func (h *sealedHandler) authorizeStatus(w http.ResponseWriter, r *http.Request, envID string, perm rbac.Permission, denied audit.Entry) bool {
	ok, err := h.allowed(r, envID, perm)
	if err != nil {
		h.logError("authorizing a sealed status route failed", err)
		response.InternalErrorCode(w, r, i18n.ErrInternalServer)
		return false
	}
	if !ok {
		denied.Severity = "warning"
		denied.Details = strings.TrimSpace(denied.Details + " reason=forbidden")
		h.app.AuditLog.Log(r, denied)
		response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
		return false
	}
	return true
}

// viewDenied is the denied row of a view of owner's sealed mount in envID.
func viewDenied(owner, envID, op string) audit.Entry {
	return audit.Entry{Action: auditSealedViewDenied, EntityType: "secret_mount", EntityID: owner, Details: "env=" + envID + " op=" + op}
}

// openView runs every check a view shares, in order: auth, permission and step-up, the rate
// limit, then the volume itself. It returns the docker client and volume, or false once it has responded.
func (h *sealedHandler) openView(w http.ResponseWriter, r *http.Request, op string) (sealedDocker, string, bool) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return nil, "", false
	}
	owner := chi.URLParam(r, "owner")
	envID := response.ParseEnvID(r)
	if envID == "" || owner == "" {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return nil, "", false
	}
	if !h.authorize(w, r, envID, PermSecretsMountView, viewDenied(owner, envID, op)) {
		return nil, "", false
	}
	n, err := h.store.RecentViews(r.Context(), user.ID, time.Now().Add(-time.Hour))
	if err != nil {
		h.logError("counting sealed views failed", err)
		response.InternalErrorCode(w, r, ErrSealedViewFailed)
		return nil, "", false
	}
	if n >= sealedViewsPerHour {
		denied := viewDenied(owner, envID, op)
		denied.Severity = "warning"
		denied.Details += " reason=rate_limited"
		h.app.AuditLog.Log(r, denied)
		response.ErrCode(w, r, http.StatusTooManyRequests, ErrSealedViewRateLimited)
		return nil, "", false
	}
	d, err := h.docker(r.Context(), envID)
	if err != nil {
		h.logError("opening docker for a sealed view failed", err)
		response.InternalErrorCode(w, r, ErrSealedViewFailed)
		return nil, "", false
	}
	vol, err := sealedVolumeOf(r.Context(), d, owner)
	if !h.viewError(w, r, err) {
		return nil, "", false
	}
	return d, vol, true
}

// viewError answers a view failure; the wrapped error can name a volume or a host path, so it is
// logged and never returned.
func (h *sealedHandler) viewError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, errSealedNotReadable):
		response.NotFoundCode(w, r, ErrSealedNotReadable)
	case errors.Is(err, errSealedPathInvalid):
		response.BadRequestCode(w, r, ErrSealedPathInvalid)
	case errors.Is(err, errSealedTooLarge):
		response.BadRequestCode(w, r, ErrSealedNotReadable)
	default:
		h.logError("sealed view failed", err)
		response.InternalErrorCode(w, r, ErrSealedViewFailed)
	}
	return false
}

// recordView writes the view row and returns false, having answered ErrSealedViewFailed, when the
// insert fails: AuditLog.Log only logs a failed write, and no view may happen without its row.
func (h *sealedHandler) recordView(w http.ResponseWriter, r *http.Request, e audit.Entry) bool {
	user := auth.UserFromContext(r.Context())
	var id, name string
	if user != nil {
		id, name = user.ID, user.Username
	}
	if err := h.app.AuditLog.RecordContext(r.Context(), id, name, e); err != nil {
		h.logError("writing the sealed view audit row failed", err)
		response.InternalErrorCode(w, r, ErrSealedViewFailed)
		return false
	}
	return true
}

// HandleSealedFiles lists the files of a sealed mount, names and sizes only. The listing is a view:
// it needs secrets.mount.view on the environment and a step-up window, and is audited first.
// GET /api/secrets/sealed/{owner}/files?env=
func (h *sealedHandler) HandleSealedFiles(w http.ResponseWriter, r *http.Request) {
	d, vol, ok := h.openView(w, r, "list")
	if !ok {
		return
	}
	owner := chi.URLParam(r, "owner")
	if !h.recordView(w, r, audit.Entry{Action: auditSealedView, Severity: "warning", EntityType: "secret_mount",
		EntityID: owner, EntityName: vol, Details: "env=" + response.ParseEnvID(r) + " op=list"}) {
		return
	}
	files, err := listSealedFiles(r.Context(), d, vol)
	if !h.viewError(w, r, err) {
		return
	}
	response.NoStore(w)
	response.OK(w, files)
}

// HandleSealedContent returns one sealed file's content. The audit row is written before the
// file is read, so a dropped connection cannot produce an unlogged disclosure.
// GET /api/secrets/sealed/{owner}/content?env=&path=
func (h *sealedHandler) HandleSealedContent(w http.ResponseWriter, r *http.Request) {
	owner := chi.URLParam(r, "owner")
	envID := response.ParseEnvID(r)
	rel, pathErr := cleanSealedPath(r.URL.Query().Get("path"))
	if pathErr != nil {
		// Checked after the caller is known, so a refusal is audited against a real principal.
		if auth.RequireAuth(r) == nil {
			response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
			return
		}
		if !h.authorize(w, r, envID, PermSecretsMountView, viewDenied(owner, envID, "read")) {
			return
		}
		denied := viewDenied(owner, envID, "read")
		denied.Severity = "warning"
		denied.Details += " reason=invalid_path"
		h.app.AuditLog.Log(r, denied)
		response.BadRequestCode(w, r, ErrSealedPathInvalid)
		return
	}
	d, vol, ok := h.openView(w, r, "read")
	if !ok {
		return
	}
	if !h.recordView(w, r, audit.Entry{Action: auditSealedView, Severity: "warning", EntityType: "secret_mount",
		EntityID: owner, EntityName: vol, Details: "env=" + envID + " op=read path=" + rel}) {
		return
	}
	body, err := readSealedFile(r.Context(), d, vol, rel)
	if !h.viewError(w, r, err) {
		return
	}
	response.NoStore(w)
	response.OK(w, SealedFileContent{Path: rel, Content: string(body)})
}

// HandleBackupKeyStatus reports the active backup key's id, setter and time; never the passphrase.
// GET /api/secrets/backup-key
func (h *sealedHandler) HandleBackupKeyStatus(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	if !h.authorizeStatus(w, r, "", PermSecretsBackupKeyManage, audit.Entry{Action: auditBackupKeyDenied, EntityType: "secret_backup_key", Details: "op=status"}) {
		return
	}
	st, err := h.store.BackupKeyStatus(r.Context())
	if err != nil {
		h.logError("reading the backup key status failed", err)
		response.InternalErrorCode(w, r, ErrSealedBackupKeyFailed)
		return
	}
	response.NoStore(w)
	response.OK(w, st)
}

// HandleSetBackupKey stores a new backup passphrase and makes it the active key; older keys stay
// so earlier backups still restore. The response is the status, never the passphrase.
// PUT /api/secrets/backup-key
func (h *sealedHandler) HandleSetBackupKey(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	if !h.authorize(w, r, "", PermSecretsBackupKeyManage, audit.Entry{Action: auditBackupKeyDenied, EntityType: "secret_backup_key", Details: "op=set"}) {
		return
	}
	var req BackupKeyRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	keyID := strings.TrimSpace(req.KeyID)
	if keyID == "" {
		keyID = "bk-" + xid.New().String()
	}
	if len([]rune(req.Passphrase)) < backupPassphraseMinRunes || len(req.Passphrase) > 1024 || !backupKeyIDPattern.MatchString(keyID) {
		response.BadRequestCode(w, r, ErrSealedBackupKeyInvalid)
		return
	}
	if err := h.store.SetBackupKey(r.Context(), keyID, []byte(req.Passphrase), user.ID); err != nil {
		if errors.Is(err, ErrBackupKeyDuplicate) {
			response.ConflictCode(w, r, ErrSealedBackupKeyDuplicate)
			return
		}
		h.logError("setting the backup key failed", err)
		response.InternalErrorCode(w, r, ErrSealedBackupKeyFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: auditBackupKeySet, Severity: "warning", EntityType: "secret_backup_key",
		EntityID: keyID, EntityName: keyID, Details: "key_id=" + keyID})
	st, err := h.store.BackupKeyStatus(r.Context())
	if err != nil {
		h.logError("reading the backup key status failed", err)
		response.InternalErrorCode(w, r, ErrSealedBackupKeyFailed)
		return
	}
	response.NoStore(w)
	response.OK(w, st)
}

// storageDenied is the denied row of a sealed-storage request for envID.
func storageDenied(envID, op string) audit.Entry {
	return audit.Entry{Action: auditSealedStorageDenied, EntityType: "environment", EntityID: envID, Details: "op=" + op}
}

// storageState builds what the panel shows for envID: the stored row plus whether the TPM opt-in
// can be offered. An unreachable daemon reads as unsupported, never as supported.
func (h *sealedHandler) storageState(ctx context.Context, envID string) (SealedStorageState, error) {
	rec, err := h.store.StorageRecord(ctx, envID)
	if err != nil {
		return SealedStorageState{}, err
	}
	out := SealedStorageState{EnvID: envID, Mode: rec.Mode, Root: rec.Root, VerifiedState: rec.VerifiedState, VerifiedAt: rec.VerifiedAt,
		AgentSetup: h.agent(ctx, envID) != nil, DefaultRoot: sealedDefaultRoot}
	if rec.Verification.State != "" {
		v := rec.Verification
		out.Verification = &v
	}
	out.TPMSupported, out.UnsupportedReason = h.tpmSupport(ctx, envID, rec.Root)
	return out, nil
}

// tpmSupport is the one place the TPM opt-in is decided. A native agent answers from the host
// itself (is there a TPM 2.0); without one, or when it cannot answer, the daemon-info rule decides.
// root is the folder the agent is asked about; empty, or outside what it accepts, means the default.
func (h *sealedHandler) tpmSupport(ctx context.Context, envID, root string) (bool, string) {
	if a := h.agent(ctx, envID); a != nil {
		if !validSetupRoot(root) {
			root = sealedDefaultRoot
		}
		if st, ok := h.agentStatus(ctx, a, root); ok {
			if st.TPM2Present {
				return true, ""
			}
			return false, tpmReasonNoTPM2
		}
	}
	d, err := h.docker(ctx, envID)
	if err != nil {
		h.logError("opening docker for the TPM check failed", err)
		return false, tpmReasonUnreachable
	}
	ok, reason, err := dockerTPMSupport(ctx, d)
	if err != nil {
		h.logError("reading daemon info for the TPM check failed", err)
	}
	return ok, reason
}

// HandleSealedStorage reports where an environment keeps its sealed volumes.
// GET /api/secrets/sealed-storage/{env}
func (h *sealedHandler) HandleSealedStorage(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := chi.URLParam(r, "env")
	if !h.authorizeStatus(w, r, "", PermSecretsSealedStorageManage, storageDenied(envID, "status")) {
		return
	}
	st, err := h.storageState(r.Context(), envID)
	if err != nil {
		h.logError("reading sealed storage failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return
	}
	response.OK(w, st)
}

// validStorageRequest normalises req: plain carries no root, tpm needs a clean root inside what setup
// accepts (/var/lib/mcharbor-sealed or one folder below), never a system data directory.
func validStorageRequest(req SealedStorageRequest) (sealedsecrets.AtRest, bool) {
	switch req.Mode {
	case docker.AtRestPlain:
		return sealedsecrets.AtRest{Mode: docker.AtRestPlain}, true
	case docker.AtRestTPM:
		root := strings.TrimSpace(req.Root)
		if !path.IsAbs(root) || path.Clean(root) != root || !validSetupRoot(root) {
			return sealedsecrets.AtRest{}, false
		}
		return sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: root}, true
	default:
		return sealedsecrets.AtRest{}, false
	}
}

// HandleSetSealedStorage changes an environment's sealed storage mode and marks every sealed
// volume there for rematerialisation at its next deploy. The TPM opt-in is refused on a host
// that cannot have it; there is no fallback.
// PUT /api/secrets/sealed-storage/{env}
func (h *sealedHandler) HandleSetSealedStorage(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := chi.URLParam(r, "env")
	if !h.authorize(w, r, "", PermSecretsSealedStorageManage, storageDenied(envID, "set")) {
		return
	}
	var req SealedStorageRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	at, ok := validStorageRequest(req)
	if !ok {
		response.BadRequestCode(w, r, ErrSealedStorageModeInvalid)
		return
	}
	prev, err := h.store.StorageRecord(r.Context(), envID)
	if err != nil {
		h.logError("reading sealed storage failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return
	}
	if at.Mode == docker.AtRestTPM {
		if supported, reason := h.tpmSupport(r.Context(), envID, at.Root); !supported {
			denied := storageDenied(envID, "set")
			denied.Severity = "warning"
			denied.Details += " reason=tpm_unsupported:" + reason
			h.app.AuditLog.Log(r, denied)
			response.BadRequestCode(w, r, ErrSealedStorageUnsupported)
			return
		}
	}
	if prev.Mode != at.Mode || prev.Root != at.Root {
		if !h.changeStorage(w, r, envID, prev, at, user.ID) {
			return
		}
	}
	st, err := h.storageState(r.Context(), envID)
	if err != nil {
		h.logError("reading sealed storage failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return
	}
	response.OK(w, st)
}

// changeStorage lists the environment's sealed volumes, stores the new mode with their marks and
// audits the change; it responds itself and returns false on failure.
func (h *sealedHandler) changeStorage(w http.ResponseWriter, r *http.Request, envID string, prev SealedStorageRecord, at sealedsecrets.AtRest, userID string) bool {
	d, err := h.docker(r.Context(), envID)
	if err != nil {
		h.logError("opening docker for a sealed storage change failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return false
	}
	volumes, err := sealedVolumeNames(r.Context(), d)
	if err != nil {
		h.logError("listing sealed volumes failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return false
	}
	if err := h.store.ChangeAtRest(r.Context(), envID, at, userID, volumes); err != nil {
		h.logError("storing sealed storage failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return false
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: auditSealedStorageChanged, Severity: "warning", EntityType: "environment",
		EntityID: envID, Details: "from=" + prev.Mode + " to=" + at.Mode + " rematerialise=" + strconv.Itoa(len(volumes))})
	return true
}
