// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// maxSourceBody bounds a source request; a config map is a handful of short settings.
const maxSourceBody = 64 << 10

// SourceTestResult is the outcome of a connection test: Reason is one of core/secrets' fixed
// reasons when OK is false, so the UI translates it and no provider text reaches the browser.
type SourceTestResult struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

// SyncRequest names the external reference whose vault copy to refresh.
type SyncRequest struct {
	Ref string `json:"ref"`
}

// SyncResult confirms which reference's copy was refreshed; the copy itself is never returned.
type SyncResult struct {
	Ref string `json:"ref"`
}

// sourcesHandler serves the external-source routes; no SQL lives here.
type sourcesHandler struct {
	h       *Handler
	store   *SourceStore
	fetcher *SourceFetcher
	decl    func(string) (plugincaps.Capability, bool)
}

func (s *sourcesHandler) respondSourceError(w http.ResponseWriter, r *http.Request, op string, err error, fallback i18n.MsgCode) {
	var ext *coresecrets.ExternalError
	switch {
	case errors.Is(err, ErrSourceInvalid):
		response.BadRequestCode(w, r, ErrSecretSourceInvalid)
	case errors.Is(err, ErrSourceCredentialsInline):
		response.BadRequestCode(w, r, ErrSecretSourceCredentialsInline)
	case errors.Is(err, ErrSourceCredentialsMissing):
		response.BadRequestCode(w, r, ErrSecretSourceCredentialsMissing)
	case errors.Is(err, ErrSourceNotFound):
		response.NotFoundCode(w, r, ErrSecretSourceNotFound)
	case errors.Is(err, ErrSourceDuplicate):
		response.ConflictCode(w, r, ErrSecretSourceDuplicate)
	case errors.Is(err, ErrSourceNotCopy):
		response.ConflictCode(w, r, ErrSecretSourceNotCopy)
	case errors.As(err, &ext):
		response.ErrCode(w, r, http.StatusBadGateway, reasonCode(ext.Reason))
	default:
		s.h.app.Logger.Error("secrets: "+op+" failed", "error", err)
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// reasonCode maps a fixed fetch reason onto the code the operator reads.
func reasonCode(reason string) i18n.MsgCode {
	switch reason {
	case coresecrets.ReasonUnavailable:
		return ErrSecretSourceUnavailable
	case coresecrets.ReasonTimeout:
		return ErrSecretSourceTimeout
	case coresecrets.ReasonDenied:
		return ErrSecretSourceDenied
	case coresecrets.ReasonNotFound:
		return ErrSecretSourceRefNotFound
	case coresecrets.ReasonSourceNotFound:
		return ErrSecretSourceNotFound
	default:
		return ErrSecretSourceFetchFailed
	}
}

func (s *sourcesHandler) available(src *SecretSource) {
	if s.decl != nil {
		_, src.Available = s.decl(src.ProviderType)
	}
}

func decodeSource(w http.ResponseWriter, r *http.Request) (SourceRequest, bool) {
	var req SourceRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSourceBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		response.BadRequestCode(w, r, ErrSecretSourceInvalid)
		return req, false
	}
	return req, true
}

// HandleSourceList returns every external source, never a credential value.
// GET /api/secrets/sources
func (s *sourcesHandler) HandleSourceList(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	list, err := s.store.List(r.Context())
	if err != nil {
		s.respondSourceError(w, r, "listing external sources", err, ErrSecretSourceListFailed)
		return
	}
	// The route gate saw the request's ?env=; each source is shown only to someone who may view
	// secrets where that source lives.
	visible := make([]SecretSource, 0, len(list))
	for i := range list {
		if !s.fetcher.holds(r.Context(), user.ID, &list[i], rbac.PermSecretsView) {
			continue
		}
		s.available(&list[i])
		visible = append(visible, list[i])
	}
	response.OK(w, visible)
}

// HandleSourceCreate adds an external source. Its login is a vault secret id; a request carrying a
// token-shaped setting is refused.
// POST /api/secrets/sources
func (s *sourcesHandler) HandleSourceCreate(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	req, ok := decodeSource(w, r)
	if !ok {
		return
	}
	src, err := s.store.Create(r.Context(), user.ID, req)
	if err != nil {
		s.respondSourceError(w, r, "creating an external source", err, ErrSecretSourceSaveFailed)
		return
	}
	s.available(src)
	s.h.app.AuditLog.Log(r, audit.Entry{Action: "create_secret_source", EntityType: "secret_source",
		EntityID: src.ID, EntityName: src.Name, Details: sourceAuditDetails(src)})
	response.Created(w, src)
}

// HandleSourceUpdate replaces an external source's settings and drops its cached values.
// PUT /api/secrets/sources/{id}
func (s *sourcesHandler) HandleSourceUpdate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSource(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	src, err := s.store.Update(r.Context(), id, req)
	if err != nil {
		s.respondSourceError(w, r, "updating an external source", err, ErrSecretSourceSaveFailed)
		return
	}
	s.fetcher.Forget(src.ID)
	s.available(src)
	s.h.app.AuditLog.Log(r, audit.Entry{Action: "update_secret_source", EntityType: "secret_source",
		EntityID: src.ID, EntityName: src.Name, Details: sourceAuditDetails(src)})
	response.OK(w, src)
}

// HandleSourceDelete removes an external source. References to it fail from then on; copies stay.
// DELETE /api/secrets/sources/{id}
func (s *sourcesHandler) HandleSourceDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	src, err := s.store.ByRef(r.Context(), id)
	if err != nil {
		s.respondSourceError(w, r, "loading an external source", err, ErrSecretSourceDeleteFailed)
		return
	}
	if err := s.store.Delete(r.Context(), src.ID); err != nil {
		s.respondSourceError(w, r, "deleting an external source", err, ErrSecretSourceDeleteFailed)
		return
	}
	s.fetcher.Forget(src.ID)
	s.h.app.AuditLog.Log(r, audit.Entry{Action: "delete_secret_source", Severity: "warning",
		EntityType: "secret_source", EntityID: src.ID, EntityName: src.Name})
	response.OKMsg(w, r, MsgSecretSourceDeleted)
}

// HandleSourceTest proves a source's address and login through its plugin's test route.
// POST /api/secrets/sources/{id}/test
func (s *sourcesHandler) HandleSourceTest(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	src, err := s.store.ByRef(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.respondSourceError(w, r, "loading an external source", err, ErrSecretSourceFetchFailed)
		return
	}
	// A test signs in with the source's login, so secrets.use is checked where the source lives,
	// whatever ?env= the route gate was shown.
	if !s.fetcher.mayUse(r.Context(), user.ID, src) {
		response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
		return
	}
	reason := s.fetcher.Test(r.Context(), src)
	if err := s.store.RecordTest(r.Context(), src.ID, reason == "", reason); err != nil {
		s.h.app.Logger.Warn("secrets: recording an external source test", "source", src.Name, "error", err)
	}
	response.OK(w, SourceTestResult{OK: reason == "", Reason: reason})
}

// HandleSourceSync refreshes the vault copy of one external reference from its source.
// POST /api/secrets/sources/sync
func (s *sourcesHandler) HandleSourceSync(w http.ResponseWriter, r *http.Request) {
	var req SyncRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSourceBody)).Decode(&req); err != nil {
		response.BadRequestCode(w, r, ErrSecretSourceInvalid)
		return
	}
	ref := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(req.Ref), "${secret:"), "}")
	if err := s.fetcher.Sync(r.Context(), ref); err != nil {
		s.respondSourceError(w, r, "syncing an external copy", err, ErrSecretSourceFetchFailed)
		return
	}
	s.h.app.AuditLog.Log(r, audit.Entry{Action: "sync_secret_source", EntityType: "secret_source",
		Details: `{"ref":` + jsonString(ref) + `}`})
	response.OK(w, SyncResult{Ref: ref})
}

func sourceAuditDetails(src *SecretSource) string {
	b, err := json.Marshal(map[string]any{"providerType": src.ProviderType, "mode": src.Mode,
		"cacheTtlSeconds": src.CacheTTLSeconds, "configKeys": len(src.Config)})
	if err != nil {
		return ""
	}
	return string(b)
}

func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}
