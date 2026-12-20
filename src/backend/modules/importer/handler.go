// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// maxFormField bounds a password, secret key or option field of the backup upload.
const maxFormField = 64 << 10

// Handler serves the import routes.
type Handler struct {
	app    *router.AppDeps
	svc    *Service
	tmpDir string
}

// NewHandler builds the handler around a ready Service; uploads stream into tmpDir.
func NewHandler(app *router.AppDeps, svc *Service, tmpDir string) *Handler {
	return &Handler{app: app, svc: svc, tmpDir: tmpDir}
}

// scanErrorCodes maps each typed scan failure to its code; the rest are a generic failure.
var scanErrorCodes = []struct {
	err    error
	code   i18n.MsgCode
	status int
}{
	{ErrArchiveCorrupt, ErrImporterArchiveCorrupt, http.StatusBadRequest},
	{ErrArchiveTooLarge, ErrImporterArchiveTooLarge, http.StatusBadRequest},
	{ErrArchiveTooManyEntries, ErrImporterArchiveTooManyEntries, http.StatusBadRequest},
	{ErrEntryTooLarge, ErrImporterEntryTooLarge, http.StatusBadRequest},
	{ErrUploadTooLarge, ErrImporterUploadTooLarge, http.StatusRequestEntityTooLarge},
	{ErrScanTimeout, ErrImporterScanTimeout, http.StatusBadRequest},
	{ErrPasswordRequired, ErrImporterPasswordRequired, http.StatusBadRequest},
	{ErrWrongPassword, ErrImporterWrongPassword, http.StatusBadRequest},
	{ErrEncryptedStore, ErrImporterEncryptedStore, http.StatusBadRequest},
	{ErrWrongSecretKey, ErrImporterWrongSecretKey, http.StatusBadRequest},
	{ErrInconsistentStore, ErrImporterInconsistentStore, http.StatusBadRequest},
	{ErrNoDatabase, ErrImporterNoDatabase, http.StatusBadRequest},
	{ErrDatabaseCorrupt, ErrImporterDatabaseCorrupt, http.StatusBadRequest},
	{ErrUnsupportedVersion, ErrImporterUnsupportedVersion, http.StatusBadRequest},
	{ErrToolNotFound, ErrImporterToolNotFound, http.StatusNotFound},
	{ErrPathRefused, ErrImporterPathRefused, http.StatusBadRequest},
	{ErrTooManyStacks, ErrImporterTooManyStacks, http.StatusBadRequest},
	{ErrSourceTooLarge, ErrImporterSourceTooLarge, http.StatusBadRequest},
	{ErrPortainerAuth, ErrImporterPortainerAuth, http.StatusBadRequest},
	{ErrPortainerDestination, ErrImporterPortainerDestination, http.StatusBadRequest},
	{ErrPortainerUnreachable, ErrImporterPortainerUnreachable, http.StatusBadGateway},
	{ErrPortainerResponse, ErrImporterPortainerResponse, http.StatusBadGateway},
	{ErrBadCA, ErrImporterBadCA, http.StatusBadRequest},
	{ErrBusy, ErrImporterBusy, http.StatusServiceUnavailable},
	{ErrSessionNotFound, ErrImporterNotFound, http.StatusNotFound},
	{ErrItemNotFound, ErrImporterNotFound, http.StatusNotFound},
	{ErrSessionClosed, ErrImporterSessionClosed, http.StatusConflict},
	{ErrInvalidChoice, ErrImporterInvalidChoice, http.StatusBadRequest},
}

// fail answers a service error with its code. A 403 carries no cause; every other answer carries
// the redacted cause, which never holds a token, password or key because no error is built from one.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, op string, fallback i18n.MsgCode, err error) {
	if errors.Is(err, ErrForbidden) {
		response.ForbiddenCode(w, r, ErrImporterForbidden)
		return
	}
	for _, m := range scanErrorCodes {
		if errors.Is(err, m.err) {
			response.ErrCodeCause(w, r, m.status, m.code, err)
			return
		}
	}
	h.app.Logger.Error("import failed", "op", op, "error", err)
	response.InternalErrorCause(w, r, fallback, err)
}

// scanAudit records a scan: the source kind and counts, never the URL, token, password or paths.
func (h *Handler) scanAudit(r *http.Request, sess *Session, envID string) {
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        "import.scanned",
		Severity:      "warning",
		EntityType:    "import",
		EntityID:      sess.ID,
		EntityName:    sess.SourceKind,
		EnvironmentID: envID,
		Details:       fmt.Sprintf(`{"sourceKind":%q,"items":%d}`, sess.SourceKind, sess.ItemCount),
	})
}

// hostPathAudit is the import.host_path_read entry for every host folder a folder scan read,
// whether detected from the tool's mounts or named by the operator.
func hostPathAudit(kind, envID string, paths []string) (audit.Entry, bool) {
	if len(paths) == 0 {
		return audit.Entry{}, false
	}
	return audit.Entry{
		Action: "import.host_path_read", Severity: "warning", EntityType: "import", EntityName: kind,
		EnvironmentID: envID, Details: "folders: " + strings.Join(paths, ", "),
	}, true
}

// HandleDetect reports the tool's container, version and folders on the environment.
// GET /imports/detect/{kind}?env=
func (h *Handler) HandleDetect(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	det, err := h.svc.Detect(r.Context(), chi.URLParam(r, "kind"), response.ParseEnvID(r))
	if err != nil {
		h.fail(w, r, "detect", ErrImporterScanFailed, err)
		return
	}
	response.OK(w, det)
}

// HandleScanFolder reads Dockge or Arcane stacks folders on the environment.
// POST /imports/scan/{kind}?env= (dockge or arcane)
func (h *Handler) HandleScanFolder(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	kind := chi.URLParam(r, "kind")
	if kind != SourceDockge && kind != SourceArcane {
		response.NotFoundCode(w, r, ErrImporterNotFound)
		return
	}
	var req ScanRequest
	if err := response.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrImporterInvalidChoice)
		return
	}
	in := ScanInput{EnvironmentID: envID, Roots: req.Roots, Depth: req.Depth, HostFolder: req.HostFolder}
	sess, err := h.svc.Scan(r.Context(), user.ID, kind, in)
	if err != nil {
		// A refused or failed read of folders the operator named is still an attempt worth recording.
		if entry, ok := hostPathAudit(kind, envID, req.Roots); ok {
			h.app.AuditLog.Log(r, entry)
		}
		h.fail(w, r, "scan "+kind, ErrImporterScanFailed, err)
		return
	}
	if entry, ok := hostPathAudit(kind, envID, sess.ReadPaths); ok {
		h.app.AuditLog.Log(r, entry)
	}
	h.scanAudit(r, sess, envID)
	response.Created(w, sess)
}

// HandleScanPortainer reads a running Portainer through its API with an access token that is
// used for the scan and never stored.
// POST /imports/scan/portainer
func (h *Handler) HandleScanPortainer(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req ScanRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, errors.New("the request body is not valid JSON"))
		return
	}
	sess, err := h.svc.Scan(r.Context(), user.ID, SourcePortainer, ScanInput{URL: req.URL, Token: req.Token, CAPEM: req.CAPEM})
	req.Token = ""
	if err != nil {
		h.fail(w, r, "scan portainer", ErrImporterScanFailed, err)
		return
	}
	h.scanAudit(r, sess, "")
	response.Created(w, sess)
}

// HandleScanPortainerBackup streams an uploaded Portainer backup to a private temp file, scans it
// and deletes it. The password and secret key come with the upload and are used once.
// POST /imports/scan/portainer-backup (multipart: file, password, secretKey)
func (h *Handler) HandleScanPortainerBackup(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	in, cleanup, err := h.readBackupUpload(r)
	defer cleanup()
	if err != nil {
		h.fail(w, r, "upload", ErrImporterScanFailed, err)
		return
	}
	sess, err := h.svc.Scan(r.Context(), user.ID, SourcePortainerBackup, in)
	if err != nil {
		h.fail(w, r, "scan backup", ErrImporterScanFailed, err)
		return
	}
	h.scanAudit(r, sess, "")
	response.Created(w, sess)
}

// readBackupUpload reads the multipart parts in any order: the file goes to a 0600 temp file
// capped at 256 MiB, the small fields stay in memory. cleanup removes the temp file.
func (h *Handler) readBackupUpload(r *http.Request) (ScanInput, func(), error) {
	var in ScanInput
	path := ""
	cleanup := func() {
		if path != "" {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				h.app.Logger.Warn("removing an import upload failed", "error", err)
			}
		}
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return in, cleanup, fmt.Errorf("%w: not a multipart upload", ErrInvalidChoice)
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return in, cleanup, uploadError(err)
		}
		switch part.FormName() {
		case "file":
			if path != "" {
				closeutil.Report(part.Close(), "import upload part")
				return in, cleanup, fmt.Errorf("%w: one file per upload", ErrInvalidChoice)
			}
			path, err = h.saveUpload(part)
			in.BackupName = uploadLabel(part.FileName())
		case "password", "secretKey":
			var b []byte
			b, err = io.ReadAll(io.LimitReader(part, maxFormField+1))
			if err == nil && len(b) > maxFormField {
				err = fmt.Errorf("%w: field too long", ErrInvalidChoice)
			}
			if part.FormName() == "password" {
				in.Password = string(b)
			} else {
				in.SecretKey = string(b)
			}
		}
		closeutil.Report(part.Close(), "import upload part")
		if err != nil {
			return in, cleanup, uploadError(err)
		}
	}
	if path == "" {
		return in, cleanup, fmt.Errorf("%w: no file", ErrInvalidChoice)
	}
	in.BackupPath = path
	return in, cleanup, nil
}

// uploadError keeps a typed error typed and turns a body over the router cap into ErrUploadTooLarge.
func uploadError(err error) error {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return ErrUploadTooLarge
	}
	return err
}

// saveUpload streams one part into a new private file under the import temp folder.
func (h *Handler) saveUpload(part io.Reader) (string, error) {
	if err := os.MkdirAll(h.tmpDir, 0o700); err != nil {
		return "", fmt.Errorf("creating the import temp folder: %w", err)
	}
	p := filepath.Join(h.tmpDir, xid.New().String()+".upload")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("creating the upload temp file: %w", err)
	}
	n, err := io.Copy(f, io.LimitReader(part, maxUploadBytes+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxUploadBytes {
		err = ErrUploadTooLarge
	}
	if err != nil {
		if rerr := os.Remove(p); rerr != nil {
			h.app.Logger.Warn("removing a refused import upload failed", "error", rerr)
		}
		return "", uploadError(err)
	}
	return p, nil
}

// uploadLabel keeps a short, printable base name of the uploaded file for the session label.
func uploadLabel(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	for len(name) > 100 || !utf8.ValidString(name) {
		name = name[:min(len(name), 100)]
		name = strings.ToValidUTF8(name, "")
	}
	if name == "." || name == "/" {
		return ""
	}
	return name
}

// HandleList lists the import sessions of environments where the caller holds imports.manage.
// GET /imports
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	list, err := h.svc.List(r.Context(), user.ID)
	if err != nil {
		h.fail(w, r, "list", ErrImporterFailed, err)
		return
	}
	response.OK(w, list)
}

// HandleGet returns one session with its items for review.
// GET /imports/{id}
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	detail, err := h.svc.Get(r.Context(), user.ID, chi.URLParam(r, "id"), i18n.FromContext(r.Context()))
	if err != nil {
		h.fail(w, r, "get", ErrImporterFailed, err)
		return
	}
	response.NoStore(w)
	response.OK(w, detail)
}

// HandleUpdateItem saves one item's review choices.
// PUT /imports/{id}/items/{itemId}
func (h *Handler) HandleUpdateItem(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var upd ItemUpdate
	if err := response.DecodeBody(r, &upd); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, errors.New("the request body is not valid JSON"))
		return
	}
	err := h.svc.UpdateItem(r.Context(), user.ID, chi.URLParam(r, "id"), chi.URLParam(r, "itemId"), upd)
	upd.RegistryPassword, upd.GitPassword = nil, nil
	if err != nil {
		h.fail(w, r, "update", ErrImporterFailed, err)
		return
	}
	response.OK(w, map[string]bool{"updated": true})
}

// HandleApply creates the approved stacks and registries; nothing is started.
// POST /imports/{id}/apply
func (h *Handler) HandleApply(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req ApplyRequest
	if err := response.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	id := chi.URLParam(r, "id")
	res, err := h.svc.Apply(r.Context(), user.ID, id, req, i18n.FromContext(r.Context()))
	if err != nil {
		h.fail(w, r, "apply", ErrImporterApplyFailed, err)
		return
	}
	for _, item := range res.Results {
		if !item.OK {
			continue
		}
		detail, merr := json.Marshal(map[string]any{"session": id, "kind": item.Kind, "vaulted": item.Secrets, "gitRepo": item.GitRepo, "provider": item.Provider, "ref": item.Stack})
		if merr != nil {
			h.app.Logger.Error("encoding the import audit detail failed", "error", merr)
		}
		h.app.AuditLog.Log(r, audit.Entry{
			Action: "import.applied", Severity: "warning", EntityType: item.Kind, EntityName: item.Name, Details: string(detail),
		})
	}
	response.OK(w, res)
}

// HandleDiscard discards a session and purges its staged files and credentials.
// DELETE /imports/{id}
func (h *Handler) HandleDiscard(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	sess, err := h.svc.Discard(r.Context(), user.ID, chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, "discard", ErrImporterFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "import.discarded", Severity: "warning", EntityType: "import", EntityID: sess.ID, EntityName: sess.SourceKind,
		EnvironmentID: sess.SourceEnvironmentID,
	})
	response.OKMsg(w, r, MsgImporterDiscarded)
}
