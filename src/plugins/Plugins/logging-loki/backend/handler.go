// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

type auditSink interface {
	Emit(event string, fields map[string]any) error
}

type pluginLogger interface {
	Error(msg string, args ...any)
}

// Handler serves the routes. It exists before Init so the route table captures a stable object.
type Handler struct {
	svc    *Service
	logger pluginLogger
	audits auditSink
}

func (h *Handler) attach(svc *Service, logger pluginLogger, audits auditSink) {
	h.svc, h.logger, h.audits = svc, logger, audits
}

func (h *Handler) logErr(msg string, args ...any) {
	if h.logger != nil {
		h.logger.Error(msg, args...)
	}
}

// audit records one action as its declared plugin.loki.* event. Fields never hold a token,
// a credential or a log line.
func (h *Handler) audit(r *http.Request, event, entity, envID, severity string, extra map[string]any) {
	if h.audits == nil {
		return
	}
	fields := map[string]any{"entity_type": entity, "entity_id": envID, "environment_id": envID, "severity": severity}
	for k, v := range extra {
		fields[k] = v
	}
	if u := auth.RequireAuth(r); u != nil {
		fields["user_id"], fields["username"] = u.ID, u.Username
	}
	if err := h.audits.Emit(event, fields); err != nil {
		h.logErr("loki: audit emit failed", "event", event, "error", err)
	}
}

// scope authenticates and reads the environment the host checked the route's key against.
func (h *Handler) scope(w http.ResponseWriter, r *http.Request) (userID, envID string, ok bool) {
	u := auth.RequireAuth(r)
	if u == nil {
		refuse(w, r, http.StatusUnauthorized, codeUnauthorized)
		return "", "", false
	}
	envID = r.URL.Query().Get("env")
	if envID == "" || !validEnvID(envID) {
		refuse(w, r, http.StatusBadRequest, codeEnvRequired)
		return "", "", false
	}
	if h.svc == nil {
		refuse(w, r, http.StatusServiceUnavailable, codeFailed)
		return "", "", false
	}
	return u.ID, envID, true
}

// pathScope is scope for routes with {env} in the path. The host checks the route's key against
// ?env=, so a path naming another environment is refused rather than acted on.
func (h *Handler) pathScope(w http.ResponseWriter, r *http.Request) (userID, envID string, ok bool) {
	userID, envID, ok = h.scope(w, r)
	if !ok {
		return "", "", false
	}
	if chi.URLParam(r, "env") != envID {
		refuse(w, r, http.StatusBadRequest, codeEnvMismatch)
		return "", "", false
	}
	return userID, envID, true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	h.logErr(msg, "error", err)
	status, code, cause := errorStatus(err)
	if cause {
		failCause(w, r, status, code, err)
		return
	}
	refuse(w, r, status, code)
}

// HandleStatus returns the store without credentials.
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.scope(w, r); !ok {
		return
	}
	view, err := h.svc.Status(r.Context())
	if err != nil {
		h.fail(w, r, "loki: reading the store", err)
		return
	}
	ok(w, view)
}

// HandleDeploy runs Loki and its gateway on the request's environment.
func (h *Handler) HandleDeploy(w http.ResponseWriter, r *http.Request) {
	userID, envID, valid := h.scope(w, r)
	if !valid {
		return
	}
	var in DeployInput
	if err := decode(w, r, &in); err != nil {
		failCause(w, r, http.StatusBadRequest, codeInvalidBody, err)
		return
	}
	st, err := h.svc.DeployStore(r.Context(), userID, envID, in)
	if err != nil {
		h.fail(w, r, "loki: deploying the store", err)
		return
	}
	h.audit(r, "plugin.loki.store.deployed", "log_store", envID, "warning", map[string]any{"url": st.URL, "host_port": st.HostPort})
	ok(w, StoreView{Store: &st, Configured: true})
}

// HandleConnect records an existing Loki.
func (h *Handler) HandleConnect(w http.ResponseWriter, r *http.Request) {
	userID, envID, valid := h.scope(w, r)
	if !valid {
		return
	}
	var in ConnectInput
	if err := decode(w, r, &in); err != nil {
		failCause(w, r, http.StatusBadRequest, codeInvalidBody, err)
		return
	}
	st, err := h.svc.ConnectStore(r.Context(), userID, envID, in)
	if err != nil {
		h.fail(w, r, "loki: connecting the store", err)
		return
	}
	h.audit(r, "plugin.loki.store.connected", "log_store", envID, "warning",
		map[string]any{"url": st.URL, "upstream_url": st.UpstreamURL, "auth_kind": st.AuthKind, "auth_secret": st.AuthSecret,
			"tenant_mode": st.TenantMode, "tls_fingerprint": st.Fingerprint})
	ok(w, StoreView{Store: &st, Configured: true})
}

// HandleRemoveStore deletes the store and, in deploy mode, its containers and stored logs.
func (h *Handler) HandleRemoveStore(w http.ResponseWriter, r *http.Request) {
	userID, envID, valid := h.scope(w, r)
	if !valid {
		return
	}
	if err := h.svc.RemoveStore(r.Context(), userID, envID); err != nil {
		h.fail(w, r, "loki: removing the store", err)
		return
	}
	h.audit(r, "plugin.loki.store.removed", "log_store", envID, "warning", nil)
	ok(w, nil)
}

// HandleTest reads the store's labels the way a search would.
func (h *Handler) HandleTest(w http.ResponseWriter, r *http.Request) {
	_, envID, valid := h.scope(w, r)
	if !valid {
		return
	}
	if err := h.svc.TestStore(r.Context(), envID); err != nil {
		h.fail(w, r, "loki: testing the store", err)
		return
	}
	ok(w, map[string]bool{"reachable": true})
}

// HandleShippers lists each environment's shipper and retention.
func (h *Handler) HandleShippers(w http.ResponseWriter, r *http.Request) {
	userID, _, valid := h.scope(w, r)
	if !valid {
		return
	}
	list, err := h.svc.Shippers(r.Context(), userID)
	if err != nil {
		h.fail(w, r, "loki: listing shippers", err)
		return
	}
	ok(w, list)
}

// HandleDeployShipper starts the environment's shipper, or issues its Kubernetes manifest.
func (h *Handler) HandleDeployShipper(w http.ResponseWriter, r *http.Request) {
	userID, envID, valid := h.pathScope(w, r)
	if !valid {
		return
	}
	var in ShipperInput
	if err := decode(w, r, &in); err != nil {
		failCause(w, r, http.StatusBadRequest, codeInvalidBody, err)
		return
	}
	sh, err := h.svc.DeployShipper(r.Context(), userID, envID, in)
	if err != nil {
		h.fail(w, r, "loki: deploying a shipper", err)
		return
	}
	h.audit(r, "plugin.loki.shipper.deployed", "log_shipper", envID, "warning", map[string]any{
		"kind": sh.Kind, "target": sh.Target, "shared_tenant_acknowledged": in.AcknowledgeSharedTenant,
		"shared_ack_by": sh.SharedAckBy, "shared_ack_at": sh.SharedAckAt,
	})
	ok(w, sh)
}

// HandleRemoveShipper stops the environment's shipper and revokes its push token.
func (h *Handler) HandleRemoveShipper(w http.ResponseWriter, r *http.Request) {
	userID, envID, valid := h.pathScope(w, r)
	if !valid {
		return
	}
	if err := h.svc.RemoveShipper(r.Context(), userID, envID); err != nil {
		h.fail(w, r, "loki: removing a shipper", err)
		return
	}
	h.audit(r, "plugin.loki.shipper.removed", "log_shipper", envID, "warning", nil)
	ok(w, nil)
}

// manifestResponse is the manifest and the cluster it is for; the host's apply broker reads both.
type manifestResponse struct {
	Manifest string `json:"manifest"`
	Target   string `json:"target"`
}

func (h *Handler) serveManifest(w http.ResponseWriter, r *http.Request, envID, via string) {
	m, target, err := h.svc.Manifest(r.Context(), envID)
	if err != nil {
		h.fail(w, r, "loki: rendering a manifest", err)
		return
	}
	h.audit(r, "plugin.loki.shipper.manifest_issued", "log_shipper", envID, "warning", map[string]any{"target": target, "via": via})
	ok(w, manifestResponse{Manifest: m, Target: target})
}

// HandleManifest is the download: the manifest with the environment's push token.
func (h *Handler) HandleManifest(w http.ResponseWriter, r *http.Request) {
	if _, envID, valid := h.pathScope(w, r); valid {
		h.serveManifest(w, r, envID, "download")
	}
}

// HandleCapabilityManifest is the log-store capability's manifest route, which the host calls
// as the requester to hand the manifest to a Kubernetes applier.
func (h *Handler) HandleCapabilityManifest(w http.ResponseWriter, r *http.Request) {
	if _, envID, valid := h.scope(w, r); valid {
		h.serveManifest(w, r, envID, "apply")
	}
}

// HandleRetention sets the environment's retention and ingest limit.
func (h *Handler) HandleRetention(w http.ResponseWriter, r *http.Request) {
	_, envID, valid := h.pathScope(w, r)
	if !valid {
		return
	}
	var in Tenant
	if err := decode(w, r, &in); err != nil {
		failCause(w, r, http.StatusBadRequest, codeInvalidBody, err)
		return
	}
	t, err := h.svc.SetRetention(r.Context(), envID, in)
	if err != nil {
		h.fail(w, r, "loki: setting retention", err)
		return
	}
	h.audit(r, "plugin.loki.retention.changed", "log_tenant", envID, "info",
		map[string]any{"retention_days": t.RetentionDays, "ingest_rate_mb": t.IngestRateMB})
	ok(w, t)
}

// HandleQuery is the log-store capability's query route. The query is audited with its
// filters, never with what it returned.
func (h *Handler) HandleQuery(w http.ResponseWriter, r *http.Request) {
	_, envID, valid := h.scope(w, r)
	if !valid {
		return
	}
	var q queryRequest
	if err := decode(w, r, &q); err != nil {
		failCause(w, r, http.StatusBadRequest, codeInvalidBody, err)
		return
	}
	if err := q.applySince(time.Now()); err != nil {
		h.fail(w, r, "loki: reading the query range", err)
		return
	}
	page, logql, err := h.svc.Query(r.Context(), envID, q)
	if err != nil {
		h.fail(w, r, "loki: querying", err)
		return
	}
	h.audit(r, "plugin.loki.query.run", "log_tenant", envID, "info", map[string]any{
		"labels": q.Labels, "mode": q.Mode, "has_text": strings.TrimSpace(q.Text) != "", "logql": logql,
		"start": q.Start.Format(time.RFC3339), "end": q.End.Format(time.RFC3339), "lines": len(page.Lines),
	})
	ok(w, page)
}

// HandleLabels is the log-store capability's labels route.
func (h *Handler) HandleLabels(w http.ResponseWriter, r *http.Request) {
	_, envID, valid := h.scope(w, r)
	if !valid {
		return
	}
	start, err1 := time.Parse(time.RFC3339Nano, r.URL.Query().Get("start"))
	end, err2 := time.Parse(time.RFC3339Nano, r.URL.Query().Get("end"))
	if err1 != nil || err2 != nil {
		refuse(w, r, http.StatusBadRequest, codeInvalidInput)
		return
	}
	labels, err := h.svc.Labels(r.Context(), envID, start, end)
	if err != nil {
		h.fail(w, r, "loki: listing labels", err)
		return
	}
	ok(w, map[string]any{"labels": labels})
}
