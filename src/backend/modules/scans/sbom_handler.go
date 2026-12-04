// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// maxSBOMQueryLen bounds the package-name and version filters of fleet search.
const maxSBOMQueryLen = 200

// unsafeFilenameChars are replaced in a download filename so an image
// reference cannot inject header syntax or a path.
var unsafeFilenameChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// GenerateSBOMInput is the body of POST /scans/sbom.
type GenerateSBOMInput struct {
	ImageRef string `json:"imageRef"`
	Format   string `json:"format"`
}

// SBOMCapability is what /scans/sbom/capability reports: the formats the
// installed scanners can generate, and which scanner instances can.
type SBOMCapability struct {
	Formats  []string `json:"formats"`
	Scanners []string `json:"scanners"`
}

// writeSBOMError maps an SBOM service error to its i18n code.
func (h *Handler) writeSBOMError(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.app.Logger.Error("scans: sbom "+op+" failed", "error", err, "env", response.ParseEnvID(r))
	switch {
	case errors.Is(err, ErrSBOMFormatInvalid):
		response.BadRequestCode(w, r, ErrSBOMInvalidFormat)
	case errors.Is(err, ErrSBOMNoGenerator):
		response.BadRequestCode(w, r, ErrSBOMUnsupported)
	case errors.Is(err, ErrSBOMImageMissing):
		response.NotFoundCode(w, r, ErrSBOMImageNotFound)
	case errors.Is(err, ErrSBOMNotStored):
		response.NotFoundCode(w, r, ErrSBOMNotFound)
	case errors.Is(err, ErrSBOMDocumentTooLarge):
		response.BadRequestCode(w, r, ErrSBOMTooLarge)
	case errors.Is(err, ErrSBOMMalformed), errors.Is(err, ErrSBOMTooManyPackages):
		response.InternalErrorCause(w, r, ErrSBOMParseFailed, err)
	case op == "generate":
		response.InternalErrorCause(w, r, ErrSBOMGenerateFailed, err)
	default:
		response.InternalErrorCause(w, r, ErrSBOMReadFailed, err)
	}
}

func imageParam(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("image"))
}

// HandleSBOMCapability reports which SBOM formats can be generated, so the
// image page can disable Generate with a reason instead of failing on click.
func (h *Handler) HandleSBOMCapability(w http.ResponseWriter, r *http.Request) {
	formats, scanners, err := h.sbom.Capability(r.Context())
	if err != nil {
		h.writeSBOMError(w, r, "capability", err)
		return
	}
	response.OK(w, SBOMCapability{Formats: formats, Scanners: scanners})
}

// HandleSBOMImage returns the stored SBOMs of one image in one environment.
func (h *Handler) HandleSBOMImage(w http.ResponseWriter, r *http.Request) {
	ref := imageParam(r)
	if ref == "" {
		response.BadRequestCode(w, r, ErrSBOMImageRequired)
		return
	}
	img, err := h.sbom.Image(r.Context(), response.ParseEnvID(r), ref)
	if err != nil {
		h.writeSBOMError(w, r, "image", err)
		return
	}
	response.OK(w, img)
}

// HandleGenerateSBOM generates and stores the SBOM of one image.
func (h *Handler) HandleGenerateSBOM(w http.ResponseWriter, r *http.Request) {
	var in GenerateSBOMInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	in.ImageRef = strings.TrimSpace(in.ImageRef)
	if in.ImageRef == "" {
		response.BadRequestCode(w, r, ErrSBOMImageRequired)
		return
	}
	rec, err := h.sbom.Generate(r.Context(), response.ParseEnvID(r), in.ImageRef, in.Format)
	if err != nil {
		h.writeSBOMError(w, r, "generate", err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "create",
		EntityType: "sbom",
		EntityID:   rec.ID,
		EntityName: in.ImageRef,
		Details:    rec.Format + " SBOM for " + rec.ImageDigest + " (" + strconv.Itoa(rec.PackageCount) + " packages, " + rec.Scanner + ")",
	})
	response.Created(w, rec)
}

// HandleSBOMDocument returns a stored SBOM as a file download.
func (h *Handler) HandleSBOMDocument(w http.ResponseWriter, r *http.Request) {
	ref := imageParam(r)
	if ref == "" {
		response.BadRequestCode(w, r, ErrSBOMImageRequired)
		return
	}
	rec, doc, err := h.sbom.Document(r.Context(), response.ParseEnvID(r), ref, r.URL.Query().Get("format"))
	if err != nil {
		h.writeSBOMError(w, r, "document", err)
		return
	}
	contentType, ext := "application/vnd.cyclonedx+json", ".cdx.json"
	if rec.Format == plugin.SBOMFormatSPDX {
		contentType, ext = "application/spdx+json", ".spdx.json"
	}
	name := strings.Trim(unsafeFilenameChars.ReplaceAllString(ref, "_"), "_.")
	if name == "" {
		name = "image"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+ext+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(doc)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(doc); err != nil {
		h.app.Logger.Warn("scans: writing SBOM download failed", "error", err)
	}
}

// HandleSBOMPackages pages through the packages of one image's SBOM.
func (h *Handler) HandleSBOMPackages(w http.ResponseWriter, r *http.Request) {
	ref := imageParam(r)
	if ref == "" {
		response.BadRequestCode(w, r, ErrSBOMImageRequired)
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	if len(search) > maxSBOMQueryLen {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	page, perPage := response.ParsePagination(r)
	items, total, err := h.sbom.Packages(r.Context(), response.ParseEnvID(r), ref, search, page, perPage)
	if err != nil {
		h.writeSBOMError(w, r, "packages", err)
		return
	}
	response.Paginated(w, items, total, page, perPage)
}

// HandleSBOMSearch answers fleet search across every environment the
// caller holds scans.view on; others are skipped, never reported.
func (h *Handler) HandleSBOMSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	below := strings.TrimSpace(r.URL.Query().Get("below"))
	if query == "" {
		response.BadRequestCode(w, r, ErrSBOMQueryRequired)
		return
	}
	if len(query) > maxSBOMQueryLen || len(below) > maxSBOMQueryLen {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	envs, err := h.sbom.ActiveEnvironments(r.Context())
	if err != nil {
		h.app.Logger.Error("scans: sbom search environments failed", "error", err)
		response.InternalErrorCause(w, r, ErrSBOMSearchFailed, err)
		return
	}
	allowed := make([]SBOMEnvironment, 0, len(envs))
	for _, env := range envs {
		ok, err := h.app.RBACService.AllowedOn(r, env.ID, PermScansView)
		if err != nil {
			h.app.Logger.Error("scans: sbom search permission check failed", "error", err, "env", env.ID)
			response.InternalErrorCause(w, r, ErrSBOMSearchFailed, err)
			return
		}
		if ok {
			allowed = append(allowed, env)
		}
	}
	res, err := h.sbom.Search(r.Context(), query, below, allowed)
	if err != nil {
		h.app.Logger.Error("scans: sbom search failed", "error", err)
		response.InternalErrorCause(w, r, ErrSBOMSearchFailed, err)
		return
	}
	response.OK(w, res)
}
