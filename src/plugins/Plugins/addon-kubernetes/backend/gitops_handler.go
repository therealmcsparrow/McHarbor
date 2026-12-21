// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// GitOps HTTP layer: parse, validate, check the extra prune key, call the service,
// audit, respond. Reads are gated on kubernetes.view, actions on kubernetes.gitops.manage
// and the Argo CD connection on kubernetes.clusters.manage, all through the manifest.

// Permission keys this file checks itself, beyond the manifest's route gate.
const (
	permGitOpsManage   = "kubernetes.gitops.manage"
	permDelete         = "kubernetes.delete"
	permClustersManage = "kubernetes.clusters.manage"
)

// Codes the GitOps routes answer with; the sentences live in i18n/<lang>/gitops.json.
const (
	codeGitOpsInvalidName      = "err.kubernetes.gitops_invalid_name"
	codeGitOpsInvalidKind      = "err.kubernetes.gitops_invalid_kind"
	codeGitOpsInvalidRevision  = "err.kubernetes.gitops_invalid_revision"
	codeGitOpsInvalidRevisions = "err.kubernetes.gitops_invalid_revisions"
	codeGitOpsInvalidVia       = "err.kubernetes.gitops_invalid_via"
	codeGitOpsNotInstalled     = "err.kubernetes.gitops_not_installed"
	codeGitOpsClusterForbidden = "err.kubernetes.gitops_cluster_forbidden"
	codeGitOpsOperationRunning = "err.kubernetes.gitops_operation_running"
	codeGitOpsConflict         = "err.kubernetes.gitops_conflict"
	codeGitOpsDeleting         = "err.kubernetes.gitops_deleting"
	codeGitOpsPruneForbidden   = "err.kubernetes.gitops_prune_forbidden"
	codeGitOpsReadFailed       = "err.kubernetes.gitops_read_failed"
	codeGitOpsActionFailed     = "err.kubernetes.gitops_action_failed"
	codeArgoNotConfigured      = "err.kubernetes.argocd_not_configured"
	codeArgoUnauthorized       = "err.kubernetes.argocd_unauthorized"
	codeArgoDenied             = "err.kubernetes.argocd_denied"
	codeArgoNotFound           = "err.kubernetes.argocd_not_found"
	codeArgoRefused            = "err.kubernetes.argocd_refused"
	codeArgoUnreachable        = "err.kubernetes.argocd_unreachable"
	codeArgoSettingsInvalid    = "err.kubernetes.argocd_settings_invalid"
	codeArgoSettingsFailed     = "err.kubernetes.argocd_settings_failed"
	msgArgoSynced              = "msg.kubernetes.argocd_synced"
	msgArgoRefreshed           = "msg.kubernetes.argocd_refreshed"
	msgFluxReconciled          = "msg.kubernetes.flux_reconciled"
	msgFluxSuspended           = "msg.kubernetes.flux_suspended"
	msgFluxResumed             = "msg.kubernetes.flux_resumed"
	msgArgoSettingsRemoved     = "msg.kubernetes.argocd_settings_removed"
)

// Audit actions, mirrored by audit_action in plugin.yaml.
const (
	auditArgoSynced          = "plugin.kubernetes.argocd.synced"
	auditArgoRefreshed       = "plugin.kubernetes.argocd.refreshed"
	auditArgoValuesRevealed  = "plugin.kubernetes.argocd.values_revealed"
	auditFluxReconciled      = "plugin.kubernetes.flux.reconciled"
	auditFluxSuspended       = "plugin.kubernetes.flux.suspended"
	auditFluxResumed         = "plugin.kubernetes.flux.resumed"
	auditArgoSettingsUpdated = "plugin.kubernetes.argocd.settings_updated"
	auditArgoSettingsRemoved = "plugin.kubernetes.argocd.settings_removed"
)

// argoAPIClient is the Argo CD API surface the handlers use, so a test can serve it.
type argoAPIClient interface {
	managedResources(ctx context.Context, namespace, name string) ([]argoManagedResource, error)
	sync(ctx context.Context, namespace, name, revision string, revisions []string, prune bool) error
}

// gitopsRuntime is the GitOps half of the plugin, wired in Init.
type gitopsRuntime struct {
	svc      *gitopsService
	settings *argoSettingsStore
	resolve  func(ctx context.Context, clusterID string) (string, error)
	exists   func(ctx context.Context, clusterID string) error
	newArgo  func(conn argoConnection) (argoAPIClient, error)
}

func defaultArgoAPI(conn argoConnection) (argoAPIClient, error) { return newArgoAPI(conn) }

// initGitOps creates the Argo CD connection table and the GitOps service. It runs after
// the client pool exists.
func (p *KubernetesPlugin) initGitOps(ctx context.Context) error {
	settings := &argoSettingsStore{db: p.host.DB, enc: p.host.Encryption}
	if err := settings.ensureSchema(ctx); err != nil {
		return err
	}
	if err := settings.purgeOrphans(ctx); err != nil && p.host.Logger != nil {
		p.host.Logger.Warn("kubernetes: purging orphaned Argo CD connections failed", "error", err)
	}
	p.gitops = &gitopsRuntime{
		svc:      newGitOpsService(newDynamicClients(p.pool).client),
		settings: settings,
		resolve:  p.pool.ResolveClusterID,
		exists: func(ctx context.Context, id string) error {
			_, err := p.store.get(ctx, id)
			return err
		},
		newArgo: defaultArgoAPI,
	}
	return nil
}

// registerGitOpsRoutes mounts the GitOps routes; each is declared in plugin.yaml.
func (p *KubernetesPlugin) registerGitOpsRoutes(reg plugin.Registry) {
	reg.Protected(http.MethodGet, "/api/kubernetes/gitops/argocd/applications", p.handleArgoApplications)
	reg.Protected(http.MethodGet, "/api/kubernetes/gitops/argocd/applications/{namespace}/{name}", p.handleArgoApplication)
	reg.Protected(http.MethodGet, "/api/kubernetes/gitops/argocd/applications/{namespace}/{name}/diff", p.handleArgoDiff)
	reg.Protected(http.MethodPost, "/api/kubernetes/gitops/argocd/applications/{namespace}/{name}/diff/reveal", p.handleArgoDiffReveal)
	reg.Protected(http.MethodPost, "/api/kubernetes/gitops/argocd/applications/{namespace}/{name}/sync", p.handleArgoSync)
	reg.Protected(http.MethodPost, "/api/kubernetes/gitops/argocd/applications/{namespace}/{name}/refresh", p.handleArgoRefresh)
	reg.Protected(http.MethodGet, "/api/kubernetes/gitops/argocd/settings", p.handleArgoSettings)
	reg.Protected(http.MethodPut, "/api/kubernetes/gitops/argocd/settings", p.handlePutArgoSettings)
	reg.Protected(http.MethodDelete, "/api/kubernetes/gitops/argocd/settings", p.handleDeleteArgoSettings)
	reg.Protected(http.MethodGet, "/api/kubernetes/gitops/flux", p.handleFlux)
	reg.Protected(http.MethodPost, "/api/kubernetes/gitops/flux/{kind}/{namespace}/{name}/reconcile", p.handleFluxReconcile)
	reg.Protected(http.MethodPost, "/api/kubernetes/gitops/flux/{kind}/{namespace}/{name}/suspend", p.handleFluxSuspend)
	reg.Protected(http.MethodPost, "/api/kubernetes/gitops/flux/{kind}/{namespace}/{name}/resume", p.handleFluxResume)
}

// --- reads ------------------------------------------------------------------

func (p *KubernetesPlugin) handleArgoApplications(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	list, err := p.gitops.svc.ArgoApplications(r.Context(), clusterID(r))
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd list failed", err, codeGitOpsReadFailed)
		return
	}
	ok(w, list)
}

func (p *KubernetesPlugin) handleArgoApplication(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	namespace, name := chi.URLParam(r, "namespace"), chi.URLParam(r, "name")
	if err := validateObjectRef(namespace, name); err != nil {
		fail(w, http.StatusBadRequest, codeGitOpsInvalidName)
		return
	}
	detail, err := p.gitops.svc.ArgoApplication(r.Context(), clusterID(r), namespace, name)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd application failed", err, codeGitOpsReadFailed)
		return
	}
	ok(w, detail)
}

// handleArgoDiff answers the field-level diff, or available:false without a token.
func (p *KubernetesPlugin) handleArgoDiff(w http.ResponseWriter, r *http.Request) {
	p.serveArgoDiff(w, r, false)
}

// handleArgoDiffReveal answers the same diff with Helm values shown, except the values under
// credential-named keys. The route is gated on kubernetes.gitops.manage and every call is audited.
func (p *KubernetesPlugin) handleArgoDiffReveal(w http.ResponseWriter, r *http.Request) {
	p.serveArgoDiff(w, r, true)
}

func (p *KubernetesPlugin) serveArgoDiff(w http.ResponseWriter, r *http.Request, reveal bool) {
	if !p.authed(w, r) {
		return
	}
	namespace, name := chi.URLParam(r, "namespace"), chi.URLParam(r, "name")
	if err := validateObjectRef(namespace, name); err != nil {
		fail(w, http.StatusBadRequest, codeGitOpsInvalidName)
		return
	}
	cluster, err := p.gitops.resolve(r.Context(), clusterID(r))
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd diff: resolving cluster failed", err, codeGitOpsReadFailed)
		return
	}
	conn, found, err := p.gitops.settings.connection(r.Context(), cluster)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd diff: reading connection failed", err, codeGitOpsReadFailed)
		return
	}
	if !found {
		ok(w, ArgoDiff{Resources: []ArgoResourceDiff{}})
		return
	}
	api, err := p.gitops.newArgo(conn)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd diff: building client failed", err, codeGitOpsReadFailed)
		return
	}
	items, err := api.managedResources(r.Context(), namespace, name)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd diff failed", err, codeGitOpsReadFailed, "cluster", cluster, "namespace", namespace, "name", name)
		return
	}
	diff := diffManaged(items, reveal)
	if reveal {
		p.auditGitOps(r, auditArgoValuesRevealed, "warning", map[string]any{
			"cluster": cluster, "namespace": namespace, "name": name, "fields": revealedFields(diff),
		})
	}
	ok(w, diff)
}

// revealedFields counts the Helm-values fields a reveal showed, for the audit record.
func revealedFields(d ArgoDiff) int {
	n := 0
	for _, res := range d.Resources {
		for _, f := range res.Fields {
			if f.Target != "" || f.Live != "" {
				if sensitiveDiffPath(res.Group, res.Kind, f.Path) {
					n++
				}
			}
		}
	}
	return n
}

func (p *KubernetesPlugin) handleFlux(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	list, err := p.gitops.svc.Flux(r.Context(), clusterID(r))
	if err != nil {
		p.gitopsFail(w, r, "kubernetes flux list failed", err, codeGitOpsReadFailed)
		return
	}
	ok(w, list)
}

// --- Argo CD actions ----------------------------------------------------------

// argoSyncBody is the sync request. Via empty takes the cluster's default.
type argoSyncBody struct {
	Via      string `json:"via"`
	Revision string `json:"revision"`
	// Revisions is one revision per source of a multi-source application, in order.
	Revisions []string `json:"revisions"`
	Prune     bool     `json:"prune"`
}

func (p *KubernetesPlugin) handleArgoSync(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	user := auth.RequireAuth(r)
	namespace, name := chi.URLParam(r, "namespace"), chi.URLParam(r, "name")
	if err := validateObjectRef(namespace, name); err != nil {
		fail(w, http.StatusBadRequest, codeGitOpsInvalidName)
		return
	}
	var body argoSyncBody
	if err := decodeBody(r, &body); err != nil && !errors.Is(err, io.EOF) {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return
	}
	body.Revision = strings.TrimSpace(body.Revision)
	for i := range body.Revisions {
		body.Revisions[i] = strings.TrimSpace(body.Revisions[i])
	}
	if validateRevision(body.Revision) != nil || validateRevisions(body.Revisions) != nil ||
		(body.Revision != "" && len(body.Revisions) > 0) {
		fail(w, http.StatusBadRequest, codeGitOpsInvalidRevision)
		return
	}
	// Prune deletes live resources Git no longer lists, so it needs the delete key on top
	// of the sync key, checked here because the route gate knows only one.
	if body.Prune && !p.userMay(r, user.ID, permDelete) {
		fail(w, http.StatusForbidden, codeGitOpsPruneForbidden)
		return
	}
	cluster, err := p.gitops.resolve(r.Context(), clusterID(r))
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd sync: resolving cluster failed", err, codeGitOpsActionFailed)
		return
	}
	settings, err := p.gitops.settings.get(r.Context(), cluster)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd sync: reading settings failed", err, codeGitOpsActionFailed)
		return
	}
	via := body.Via
	if via == "" {
		via = settings.DefaultSyncVia
	}
	switch via {
	case syncViaArgoCD:
		err = p.syncThroughArgo(r.Context(), cluster, namespace, name, body)
	case syncViaKubernetes:
		_, err = p.gitops.svc.ArgoSyncKubernetes(r.Context(), cluster, namespace, name, user.Username, body.Revision, body.Revisions, body.Prune)
	default:
		fail(w, http.StatusBadRequest, codeGitOpsInvalidVia)
		return
	}
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd sync failed", err, codeGitOpsActionFailed,
			"cluster", cluster, "namespace", namespace, "name", name, "via", via)
		return
	}
	severity := ""
	if body.Prune {
		severity = "warning"
	}
	p.auditGitOps(r, auditArgoSynced, severity, map[string]any{
		"cluster": cluster, "namespace": namespace, "name": name,
		"via": via, "prune": body.Prune, "revision": body.Revision, "revisions": body.Revisions,
	})
	okMsg(w, msgArgoSynced)
}

// syncThroughArgo is the Argo CD API path; without a stored token it is refused.
func (p *KubernetesPlugin) syncThroughArgo(ctx context.Context, cluster, namespace, name string, body argoSyncBody) error {
	conn, found, err := p.gitops.settings.connection(ctx, cluster)
	if err != nil {
		return err
	}
	if !found {
		return errArgoNotConfigured
	}
	api, err := p.gitops.newArgo(conn)
	if err != nil {
		return err
	}
	if err := api.sync(ctx, namespace, name, body.Revision, body.Revisions, body.Prune); err != nil {
		return err
	}
	p.gitops.svc.invalidate(cluster)
	return nil
}

type argoRefreshBody struct {
	Hard bool `json:"hard"`
}

func (p *KubernetesPlugin) handleArgoRefresh(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	namespace, name := chi.URLParam(r, "namespace"), chi.URLParam(r, "name")
	var body argoRefreshBody
	if err := decodeBody(r, &body); err != nil && !errors.Is(err, io.EOF) {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return
	}
	cluster, err := p.gitops.svc.ArgoRefresh(r.Context(), clusterID(r), namespace, name, body.Hard)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd refresh failed", err, codeGitOpsActionFailed,
			"cluster", cluster, "namespace", namespace, "name", name)
		return
	}
	p.auditGitOps(r, auditArgoRefreshed, "", map[string]any{
		"cluster": cluster, "namespace": namespace, "name": name, "hard": body.Hard,
	})
	okMsg(w, msgArgoRefreshed)
}

// --- Flux actions -------------------------------------------------------------

func (p *KubernetesPlugin) handleFluxReconcile(w http.ResponseWriter, r *http.Request) {
	p.fluxAction(w, r, auditFluxReconciled, "", msgFluxReconciled, func(ctx context.Context, cluster, kind, ns, name string) (string, error) {
		return p.gitops.svc.FluxReconcile(ctx, cluster, kind, ns, name)
	})
}

// handleFluxSuspend stops reconciliation, which also hides drift from Flux's own
// correction, so it is audited at warning.
func (p *KubernetesPlugin) handleFluxSuspend(w http.ResponseWriter, r *http.Request) {
	p.fluxAction(w, r, auditFluxSuspended, "warning", msgFluxSuspended, func(ctx context.Context, cluster, kind, ns, name string) (string, error) {
		return p.gitops.svc.FluxSuspend(ctx, cluster, kind, ns, name, true)
	})
}

func (p *KubernetesPlugin) handleFluxResume(w http.ResponseWriter, r *http.Request) {
	p.fluxAction(w, r, auditFluxResumed, "", msgFluxResumed, func(ctx context.Context, cluster, kind, ns, name string) (string, error) {
		return p.gitops.svc.FluxSuspend(ctx, cluster, kind, ns, name, false)
	})
}

func (p *KubernetesPlugin) fluxAction(w http.ResponseWriter, r *http.Request, action, severity, msg string,
	run func(ctx context.Context, cluster, kind, ns, name string) (string, error)) {
	if !p.authed(w, r) {
		return
	}
	kind, namespace, name := chi.URLParam(r, "kind"), chi.URLParam(r, "namespace"), chi.URLParam(r, "name")
	if _, known := fluxKinds[kind]; !known {
		fail(w, http.StatusBadRequest, codeGitOpsInvalidKind)
		return
	}
	cluster, err := run(r.Context(), clusterID(r), kind, namespace, name)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes flux action failed", err, codeGitOpsActionFailed,
			"action", action, "cluster", cluster, "kind", kind, "namespace", namespace, "name", name)
		return
	}
	p.auditGitOps(r, action, severity, map[string]any{
		"cluster": cluster, "kind": kind, "namespace": namespace, "name": name,
	})
	okMsg(w, msg)
}

// --- Argo CD connection -------------------------------------------------------

func (p *KubernetesPlugin) settingsCluster(w http.ResponseWriter, r *http.Request) (string, bool) {
	cluster, err := p.gitops.resolve(r.Context(), clusterID(r))
	if err == nil {
		err = p.gitops.exists(r.Context(), cluster)
	}
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd settings: resolving cluster failed", err, codeArgoSettingsFailed)
		return "", false
	}
	return cluster, true
}

func (p *KubernetesPlugin) handleArgoSettings(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	cluster, found := p.settingsCluster(w, r)
	if !found {
		return
	}
	settings, err := p.gitops.settings.get(r.Context(), cluster)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd settings read failed", err, codeArgoSettingsFailed)
		return
	}
	ok(w, settings)
}

func (p *KubernetesPlugin) handlePutArgoSettings(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	cluster, found := p.settingsCluster(w, r)
	if !found {
		return
	}
	var in ArgoSettingsInput
	if err := decodeBody(r, &in); err != nil {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return
	}
	settings, err := p.gitops.settings.put(r.Context(), cluster, in)
	if err != nil {
		p.gitopsFail(w, r, "kubernetes argocd settings save failed", err, codeArgoSettingsFailed, "cluster", cluster)
		return
	}
	// The token and CA are named as changed or not, never recorded.
	p.auditGitOps(r, auditArgoSettingsUpdated, "", map[string]any{
		"cluster": cluster, "serverUrl": settings.ServerURL, "defaultSyncVia": settings.DefaultSyncVia,
		"tokenChanged": in.APIToken != nil, "caChanged": in.CACert != nil,
	})
	ok(w, settings)
}

func (p *KubernetesPlugin) handleDeleteArgoSettings(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	cluster, found := p.settingsCluster(w, r)
	if !found {
		return
	}
	if err := p.gitops.settings.remove(r.Context(), cluster); err != nil {
		p.gitopsFail(w, r, "kubernetes argocd settings delete failed", err, codeArgoSettingsFailed, "cluster", cluster)
		return
	}
	p.auditGitOps(r, auditArgoSettingsRemoved, "", map[string]any{"cluster": cluster})
	okMsg(w, msgArgoSettingsRemoved)
}

// --- shared -------------------------------------------------------------------

// userMay asks the host's RBAC with the same environment the route gate used. A missing
// handle or an error denies.
func (p *KubernetesPlugin) userMay(r *http.Request, userID, perm string) bool {
	if p.host.RBAC == nil || userID == "" {
		return false
	}
	allowed, err := p.host.RBAC.HasPermission(userID, r.URL.Query().Get("env"), perm)
	if err != nil {
		p.logErr("kubernetes permission check failed", err, "permission", perm)
		return false
	}
	return allowed
}

// mayReadRemoteDetail reports whether the caller may see a remote endpoint's own text
// (Argo CD's refusal message, a transport error naming the server): kubernetes.clusters.manage.
func (p *KubernetesPlugin) mayReadRemoteDetail(r *http.Request) bool {
	u := auth.RequireAuth(r)
	return u != nil && p.userMay(r, u.ID, permClustersManage)
}

// auditGitOps records the action against the caller, with a severity when the host
// supports one, and falls back to the plain emit on an older host.
func (p *KubernetesPlugin) auditGitOps(r *http.Request, action, severity string, fields map[string]any) {
	if p.host.Audit == nil {
		return
	}
	if actor, isActor := p.host.Audit.(plugin.AuditActorHandle); isActor {
		userID := ""
		if u := auth.RequireAuth(r); u != nil {
			userID = u.ID
		}
		if err := actor.EmitEvent(plugin.AuditEvent{Action: action, UserID: userID, Severity: severity, Fields: fields}); err != nil {
			p.logErr("kubernetes gitops audit failed", err, "action", action)
		}
		return
	}
	p.audit(action, fields)
}

// gitopsFail logs the real error and answers with the code that names it.
func (p *KubernetesPlugin) gitopsFail(w http.ResponseWriter, r *http.Request, msg string, err error, fallback string, args ...any) {
	p.logErr(msg, err, args...)
	var access *gitopsAccessError
	var refused *argoRefusedError
	switch {
	case errors.Is(err, errGitOpsBadName):
		fail(w, http.StatusBadRequest, codeGitOpsInvalidName)
	case errors.Is(err, errGitOpsBadKind):
		fail(w, http.StatusBadRequest, codeGitOpsInvalidKind)
	case errors.Is(err, errGitOpsBadRevision):
		fail(w, http.StatusBadRequest, codeGitOpsInvalidRevision)
	case errors.Is(err, errGitOpsBadRevisions):
		fail(w, http.StatusBadRequest, codeGitOpsInvalidRevisions)
	case errors.Is(err, errGitOpsNotInstalled):
		fail(w, http.StatusNotFound, codeGitOpsNotInstalled)
	case errors.Is(err, errGitOpsOperationRunning):
		fail(w, http.StatusConflict, codeGitOpsOperationRunning)
	case errors.Is(err, errGitOpsConflict):
		fail(w, http.StatusConflict, codeGitOpsConflict)
	case errors.Is(err, errGitOpsDeleting):
		fail(w, http.StatusConflict, codeGitOpsDeleting)
	case errors.As(err, &access):
		// The upstream refusal is the cluster's RBAC, not McHarbor's: 502, and the detail
		// names the verb and resource (Error() carries nothing else).
		failCause(w, r, http.StatusBadGateway, codeGitOpsClusterForbidden, access)
	case errors.Is(err, ErrNoClusters), errors.Is(err, errClusterNotFound), errors.Is(err, ErrNotACluster):
		fail(w, http.StatusNotFound, codeClusterNotFound)
	case apierrors.IsNotFound(err):
		fail(w, http.StatusNotFound, codeNotFound)
	case errors.Is(err, errArgoNotConfigured):
		fail(w, http.StatusBadRequest, codeArgoNotConfigured)
	case errors.Is(err, errArgoUnauthorized):
		fail(w, http.StatusBadGateway, codeArgoUnauthorized)
	case errors.Is(err, errArgoDenied):
		fail(w, http.StatusBadGateway, codeArgoDenied)
	case errors.Is(err, errArgoNotFound):
		fail(w, http.StatusNotFound, codeArgoNotFound)
	case errors.As(err, &refused) && refused.operationInProgress():
		fail(w, http.StatusConflict, codeGitOpsOperationRunning)
	case errors.As(err, &refused):
		// Argo CD's own text is the remote server's words: only someone who manages the
		// cluster connections gets it as detail; everyone else gets the code.
		if p.mayReadRemoteDetail(r) {
			failCause(w, r, http.StatusConflict, codeArgoRefused, refused)
			return
		}
		fail(w, http.StatusConflict, codeArgoRefused)
	case errors.Is(err, errArgoUnreachable):
		if p.mayReadRemoteDetail(r) {
			failCause(w, r, http.StatusBadGateway, codeArgoUnreachable, err)
			return
		}
		fail(w, http.StatusBadGateway, codeArgoUnreachable)
	case errors.Is(err, errArgoSettingsInvalid):
		failCause(w, r, http.StatusBadRequest, codeArgoSettingsInvalid, err)
	default:
		failCause(w, r, http.StatusInternalServerError, fallback, err)
	}
}
