// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// Audit actions of the file browser. Rows carry paths and names, never file contents.
const (
	AuditFileDownload = "volume.file_download"
	AuditFileWrite    = "volume.file_write"
	AuditFileDelete   = "volume.file_delete"
)

// maxJSONBodyBytes bounds a JSON request; the editor's 1 MiB of text can double when escaped.
const maxJSONBodyBytes = 4 << 20

// downloadsPerMinute is each user's budget of downloads and editor opens.
const downloadsPerMinute = 60

// listingsPerMinute is each user's budget of folder listings. Each one creates a helper and
// reads an archive, so it is limited too, with room for clicking through folders.
const listingsPerMinute = 120

// FilePathRequest names one path inside a volume.
type FilePathRequest struct {
	Path string `json:"path"`
}

// FileRenameRequest renames the entry at Path to NewName in the same folder.
type FileRenameRequest struct {
	Path    string `json:"path"`
	NewName string `json:"newName"`
}

// FileWriteRequest replaces the text file at Path with Content.
type FileWriteRequest struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// fileOp names the operation a failure belongs to, so one size error maps to the right code.
type fileOp int

const (
	opBrowse fileOp = iota
	opDownload
	opEdit
	opUpload
	opWrite
	opDelete
)

func (op fileOp) fallback() i18n.MsgCode {
	switch op {
	case opBrowse:
		return ErrVolumeFileBrowseFailed
	case opDownload:
		return ErrVolumeFileDownloadFailed
	case opDelete:
		return ErrVolumeFileDeleteFailed
	default:
		return ErrVolumeFileWriteFailed
	}
}

func (op fileOp) tooLarge() i18n.MsgCode {
	switch op {
	case opEdit:
		return ErrVolumeFileTooLargeToEdit
	case opUpload:
		return ErrVolumeUploadTooLarge
	default:
		return ErrVolumeFileTooLarge
	}
}

// refusals maps the service's sentinels to a status and a code; anything else is a server fault.
var refusals = []struct {
	err    error
	status int
	code   i18n.MsgCode
}{
	{ErrFilePathInvalid, http.StatusBadRequest, ErrVolumeFilePathInvalid},
	{ErrFileNameInvalid, http.StatusBadRequest, ErrVolumeFileNameInvalid},
	{ErrRootRefused, http.StatusBadRequest, ErrVolumeFileRootRefused},
	{ErrUploadEmpty, http.StatusBadRequest, ErrVolumeUploadEmpty},
	{ErrFileNotFound, http.StatusNotFound, ErrVolumeFileNotFound},
	{ErrFileSymlink, http.StatusConflict, ErrVolumeFileSymlink},
	{ErrNotADirectory, http.StatusConflict, ErrVolumeFileNotDir},
	{ErrIsADirectory, http.StatusConflict, ErrVolumeFileIsDir},
	{ErrFileNotRegular, http.StatusConflict, ErrVolumeFileNotRegular},
	{ErrFileExists, http.StatusConflict, ErrVolumeFileExists},
	{ErrBindBackedVolume, http.StatusConflict, ErrVolumeBindBacked},
	{ErrFileNotText, http.StatusUnsupportedMediaType, ErrVolumeFileNotText},
}

// filesFail answers a failed file operation: a refusal with its own code, a fault logged with
// its real error and answered with the operation's code and the redacted cause.
func (h *Handler) filesFail(w http.ResponseWriter, r *http.Request, op fileOp, envID, name string, err error) {
	for _, ref := range refusals {
		if errors.Is(err, ref.err) {
			response.ErrCodeCause(w, r, ref.status, ref.code, err)
			return
		}
	}
	switch {
	case errors.Is(err, ErrFileTooLarge):
		response.ErrCodeCause(w, r, http.StatusRequestEntityTooLarge, op.tooLarge(), err)
	case errors.Is(err, coredocker.ErrProtectedResource):
		response.ForbiddenCode(w, r, i18n.ErrProtectedTarget)
	case cerrdefs.IsNotFound(err):
		response.NotFoundCode(w, r, ErrVolumeNotFound)
	case errors.Is(err, helperctr.ErrImageUnavailable):
		h.app.Logger.Error("volume files: helper image unavailable", "env", envID, "volume", name, "image", helperctr.Image, "error", err)
		response.ServiceUnavailableCause(w, r, ErrVolumeHelperImage, err)
	default:
		h.app.Logger.Error("volume files: operation failed", "env", envID, "volume", name, "error", err)
		response.InternalErrorCause(w, r, op.fallback(), err)
	}
}

// auditPath is the path as the operation used it, cleaned; "/" names the volume root. Every
// caller audits after the service accepted the path, so cleaning cannot fail there.
func auditPath(raw string) string {
	rel, err := cleanRelPath(raw)
	if err != nil {
		return "(invalid)"
	}
	return "/" + rel
}

func (h *Handler) auditFile(r *http.Request, action, envID, name, details string) {
	if h.app.AuditLog == nil {
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: action, EntityType: "volume", EntityID: name, EntityName: name,
		EnvironmentID: envID, Details: details,
	})
}

// fileRateKey buckets the download budget per user, so one account cannot drain a volume
// through many tabs while another waits.
func fileRateKey(r *http.Request) string {
	if u := auth.RequireAuth(r); u != nil {
		return "volume-files:" + u.ID
	}
	return ""
}

func decodeSmall(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	return response.DecodeBody(r, target)
}

// HandleFilesList lists one folder of a volume.
// GET /volumes/{name}/files?path=
func (h *Handler) HandleFilesList(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	out, err := h.files.List(r.Context(), envID, name, r.URL.Query().Get("path"))
	if err != nil {
		h.filesFail(w, r, opBrowse, envID, name, err)
		return
	}
	response.OK(w, out)
}

// HandleFilesDownload streams one file, or a folder as a tar, after auditing the path.
// GET /volumes/{name}/files/download?path=
func (h *Handler) HandleFilesDownload(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	rawPath := r.URL.Query().Get("path")
	extendTransferDeadlines(w, false, true)
	started := false
	sent := &countingWriter{w: w}
	err := h.files.Download(r.Context(), envID, name, rawPath, func(meta DownloadMeta) (io.Writer, error) {
		h.auditFile(r, AuditFileDownload, envID, name, "path="+auditPath(rawPath))
		hdr := w.Header()
		hdr.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": meta.Name}))
		hdr.Set("X-Content-Type-Options", "nosniff")
		hdr.Set("Cache-Control", "no-store")
		if meta.Dir {
			hdr.Set("Content-Type", "application/x-tar")
		} else {
			hdr.Set("Content-Type", "application/octet-stream")
			hdr.Set("Content-Length", strconv.FormatInt(meta.Size, 10))
		}
		w.WriteHeader(http.StatusOK)
		started = true
		return sent, nil
	})
	if err == nil {
		return
	}
	if started {
		// The 200 is already sent. Ending the response normally would hand the client a short
		// body it could take for the whole file, so the connection is aborted instead.
		h.app.Logger.Warn("volume files: download aborted mid-stream", "env", envID, "volume", name,
			"path", auditPath(rawPath), "bytes_sent", sent.n, "error", err)
		// The telemetry middleware ends its span only on a normal return, which an abort is not.
		span := trace.SpanFromContext(r.Context())
		span.SetStatus(codes.Error, "download aborted mid-stream")
		span.End()
		panic(http.ErrAbortHandler) // panic-ok: net/http's documented way to abort a response mid-stream
	}
	h.filesFail(w, r, opDownload, envID, name, err)
}

// countingWriter counts the bytes a download has sent, for the line logged when it is aborted.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// extendTransferDeadlines moves the server's per-request read and write deadlines (30 s and
// 120 s) out to helperctr.MaxLifetime, the longest a file operation may run, as container_backups
// does for its archive transfers.
func extendTransferDeadlines(w http.ResponseWriter, read, write bool) {
	deadline := time.Now().Add(helperctr.MaxLifetime)
	controller := http.NewResponseController(w)
	if read {
		if err := controller.SetReadDeadline(deadline); err != nil {
			slog.Debug("volume files: extending read deadline unsupported", "error", err)
		}
	}
	if write {
		if err := controller.SetWriteDeadline(deadline); err != nil {
			slog.Debug("volume files: extending write deadline unsupported", "error", err)
		}
	}
}

// HandleFilesContent opens a text file of at most 1 MiB for the editor; it reveals contents, so
// it is audited as a download.
// GET /volumes/{name}/files/content?path=
func (h *Handler) HandleFilesContent(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	rawPath := r.URL.Query().Get("path")
	out, err := h.files.ReadText(r.Context(), envID, name, rawPath)
	if err != nil {
		h.filesFail(w, r, opEdit, envID, name, err)
		return
	}
	h.auditFile(r, AuditFileDownload, envID, name, "path="+auditPath(out.Path)+" view=editor")
	response.NoStore(w)
	response.OK(w, out)
}

// HandleFilesSave replaces a text file with the editor's content.
// PUT /volumes/{name}/files/content
func (h *Handler) HandleFilesSave(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	var req FileWriteRequest
	if err := decodeSmall(w, r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.files.WriteText(r.Context(), envID, name, req.Path, req.Content); err != nil {
		h.filesFail(w, r, opEdit, envID, name, err)
		return
	}
	h.auditFile(r, AuditFileWrite, envID, name, "op=edit path="+auditPath(req.Path))
	response.NoContent(w)
}

// HandleFilesMkdir creates one folder.
// POST /volumes/{name}/files/folders
func (h *Handler) HandleFilesMkdir(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	var req FilePathRequest
	if err := decodeSmall(w, r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.files.Mkdir(r.Context(), envID, name, req.Path); err != nil {
		h.filesFail(w, r, opWrite, envID, name, err)
		return
	}
	h.auditFile(r, AuditFileWrite, envID, name, "op=mkdir path="+auditPath(req.Path))
	response.NoContent(w)
}

// HandleFilesRename renames a file, folder or link within its folder.
// POST /volumes/{name}/files/rename
func (h *Handler) HandleFilesRename(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	var req FileRenameRequest
	if err := decodeSmall(w, r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.files.Rename(r.Context(), envID, name, req.Path, req.NewName); err != nil {
		h.filesFail(w, r, opWrite, envID, name, err)
		return
	}
	h.auditFile(r, AuditFileWrite, envID, name, "op=rename path="+auditPath(req.Path)+" to="+req.NewName)
	response.NoContent(w)
}

// HandleFilesDelete deletes a file, a link or a folder with everything in it.
// DELETE /volumes/{name}/files?path=
func (h *Handler) HandleFilesDelete(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	rawPath := r.URL.Query().Get("path")
	if err := h.files.Delete(r.Context(), envID, name, rawPath); err != nil {
		h.filesFail(w, r, opDelete, envID, name, err)
		return
	}
	h.auditFile(r, AuditFileDelete, envID, name, "path="+auditPath(rawPath))
	response.NoContent(w)
}

// HandleFilesUpload writes the multipart "files" parts into the folder ?path= names. Each part
// is spooled to a temporary file first, because an archive entry needs its size up front.
// POST /volumes/{name}/files/upload?path=&overwrite=true
func (h *Handler) HandleFilesUpload(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID, name := response.ParseEnvID(r), chi.URLParam(r, "name")
	rawDir := r.URL.Query().Get("path")
	extendTransferDeadlines(w, true, true)
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
	files, cleanup, err := spoolUpload(r)
	defer cleanup()
	if err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig), errors.Is(err, ErrFileTooLarge):
			response.ErrCodeCause(w, r, http.StatusRequestEntityTooLarge, ErrVolumeUploadTooLarge, err)
		default:
			response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		}
		return
	}
	if err := h.files.Upload(r.Context(), envID, name, rawDir, files, r.URL.Query().Get("overwrite") == "true"); err != nil {
		h.filesFail(w, r, opUpload, envID, name, err)
		return
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}
	h.auditFile(r, AuditFileWrite, envID, name, auditUploadDetails(rawDir, names))
	response.OK(w, UploadResult{Uploaded: len(files)})
}

// UploadResult is what an upload answers: an envelope, because the browser's progress upload
// reads one.
type UploadResult struct {
	Uploaded int `json:"uploaded"`
}

// auditUploadDetails names the folder and the first twenty file names of an upload.
func auditUploadDetails(dir string, names []string) string {
	shown := names
	more := ""
	if len(shown) > 20 {
		shown, more = shown[:20], fmt.Sprintf(" (+%d more)", len(names)-20)
	}
	return "op=upload path=" + auditPath(dir) + " files=" + strings.Join(shown, ",") + more
}

// spoolUpload copies each "files" part to a temporary file within the request's byte budget. The
// cleanup closes and removes every file and is safe to call on any return.
func spoolUpload(r *http.Request) ([]UploadFile, func(), error) {
	var temps []*os.File
	cleanup := func() {
		for _, f := range temps {
			if err := f.Close(); err != nil {
				slog.Debug("volume files: closing an upload spool failed", "error", err)
			}
			if err := os.Remove(f.Name()); err != nil {
				slog.Warn("volume files: removing an upload spool failed", "file", f.Name(), "error", err)
			}
		}
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, cleanup, fmt.Errorf("reading the upload: %w", err)
	}
	var files []UploadFile
	var total int64
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, cleanup, fmt.Errorf("reading the upload: %w", err)
		}
		if part.FormName() != "files" || part.FileName() == "" {
			continue
		}
		if len(files) == maxUploadFiles {
			return nil, cleanup, ErrFileTooLarge
		}
		f, err := os.CreateTemp("", "mcharbor-volume-upload-*")
		if err != nil {
			return nil, cleanup, fmt.Errorf("spooling the upload: %w", err)
		}
		temps = append(temps, f)
		n, err := io.Copy(f, io.LimitReader(part, maxUploadBytes-total+1))
		if err != nil {
			return nil, cleanup, fmt.Errorf("spooling the upload: %w", err)
		}
		total += n
		if total > maxUploadBytes {
			return nil, cleanup, ErrFileTooLarge
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, cleanup, fmt.Errorf("rewinding the upload: %w", err)
		}
		files = append(files, UploadFile{Name: part.FileName(), Size: n, Body: f})
	}
	return files, cleanup, nil
}

// newFileService wires the file browser to the shared Docker pool.
func (h *Handler) newFileService() *FileService {
	pool := h.app.DockerPool
	return NewFileService(func(ctx context.Context, envID string) (fileDocker, error) {
		c, err := pool.GetContext(ctx, envID)
		if err != nil {
			return nil, fmt.Errorf("docker connection failed: %w", err)
		}
		return c, nil
	}, h.app.Logger)
}
