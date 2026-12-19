// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Policy packs HTTP layer: parse, validate, call the service, audit, respond. Reads and
// the dry-run preview ride on kubernetes.view; apply and revert need
// kubernetes.policy.manage, all through the manifest's route gate.

// permPolicyManage is the key apply and revert are gated on.
const permPolicyManage = "kubernetes.policy.manage"

// Codes the policy routes answer with; the sentences live in i18n/<lang>/policies.json.
const (
	codePolicyInvalidNamespace = "err.kubernetes.policy_invalid_namespace"
	codePolicyUnknownPack      = "err.kubernetes.policy_unknown_pack"
	codePolicyInvalidLevel     = "err.kubernetes.policy_invalid_level"
	codePolicyInvalidParams    = "err.kubernetes.policy_invalid_params"
	codePolicySystemNamespace  = "err.kubernetes.policy_system_namespace"
	codePolicyUnacknowledged   = "err.kubernetes.policy_violations_unacknowledged"
	codePolicyConflict         = "err.kubernetes.policy_conflict"
	codePolicyPreviewStale     = "err.kubernetes.policy_preview_stale"
	codePolicyForeignObject    = "err.kubernetes.policy_foreign_object"
	codePolicyNotAssigned      = "err.kubernetes.policy_not_assigned"
	codePolicyVersionUnknown   = "err.kubernetes.policy_version_unknown"
	codePolicyClusterForbidden = "err.kubernetes.policy_cluster_forbidden"
	codePolicyReadFailed       = "err.kubernetes.policy_read_failed"
	codePolicyApplyFailed      = "err.kubernetes.policy_apply_failed"
	codePolicyRevertFailed     = "err.kubernetes.policy_revert_failed"
)

// Audit actions, mirrored by audit_action in plugin.yaml.
const (
	auditPolicyApplied  = "plugin.kubernetes.policy.applied"
	auditPolicyReverted = "plugin.kubernetes.policy.reverted"
)

// policyRuntime is the policy half of the plugin, wired in Init.
type policyRuntime struct {
	svc *policyService
}

// initPolicies creates the assignments table and the policy service.
func (p *KubernetesPlugin) initPolicies(ctx context.Context) error {
	store := &policyStore{db: p.host.DB}
	if err := store.ensureSchema(ctx); err != nil {
		return err
	}
	if err := store.purgeOrphans(ctx); err != nil && p.host.Logger != nil {
		p.host.Logger.Warn("kubernetes: purging orphaned policy assignments failed", "error", err)
	}
	svc := newPolicyService(p.policyClients, store)
	svc.log = p.host.Logger
	p.policy = &policyRuntime{svc: svc}
	return nil
}

// policyClients resolves the cluster, its namespace scope and its clientset.
func (p *KubernetesPlugin) policyClients(ctx context.Context, clusterID string) (policyCluster, string, string, error) {
	id, err := p.pool.ResolveClusterID(ctx, clusterID)
	if err != nil {
		return nil, "", "", err
	}
	cluster, err := p.store.get(ctx, id)
	if err != nil {
		return nil, id, "", err
	}
	cs, err := p.pool.Get(ctx, id)
	if err != nil {
		return nil, id, "", err
	}
	return kubePolicyCluster{cs: cs}, id, strings.TrimSpace(cluster.Namespace), nil
}

// registerPolicyRoutes mounts the policy routes; each is declared in plugin.yaml.
func (p *KubernetesPlugin) registerPolicyRoutes(reg plugin.Registry) {
	reg.Protected(http.MethodGet, "/api/kubernetes/policies", p.handlePolicies)
	reg.Protected(http.MethodGet, "/api/kubernetes/policies/packs", p.handlePolicyPacks)
	reg.Protected(http.MethodPost, "/api/kubernetes/policies/preview", p.handlePolicyPreview)
	reg.Protected(http.MethodPost, "/api/kubernetes/policies/apply", p.handlePolicyApply)
	reg.Protected(http.MethodPost, "/api/kubernetes/policies/revert", p.handlePolicyRevert)
}

func (p *KubernetesPlugin) handlePolicies(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	out, err := p.policy.svc.Overview(r.Context(), clusterID(r), strings.TrimSpace(r.URL.Query().Get("target")))
	if err != nil {
		p.policyFail(w, r, "kubernetes policy check failed", err, codePolicyReadFailed)
		return
	}
	ok(w, out)
}

func (p *KubernetesPlugin) handlePolicyPacks(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	ok(w, policyPacks())
}

func (p *KubernetesPlugin) handlePolicyPreview(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	var req PolicyRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return
	}
	out, cluster, err := p.policy.svc.Preview(r.Context(), clusterID(r), req)
	if err != nil {
		p.policyFail(w, r, "kubernetes policy preview failed", err, codePolicyReadFailed,
			"cluster", cluster, "namespace", req.Namespace, "pack", req.Pack)
		return
	}
	ok(w, out)
}

func (p *KubernetesPlugin) handlePolicyApply(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	user := auth.RequireAuth(r)
	var req PolicyRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return
	}
	out, cluster, err := p.policy.svc.Apply(r.Context(), clusterID(r), user.Username, req)
	if err != nil {
		p.policyFail(w, r, "kubernetes policy apply failed", err, codePolicyApplyFailed,
			"cluster", cluster, "namespace", req.Namespace, "pack", req.Pack)
		return
	}
	p.auditGitOps(r, auditPolicyApplied, policyApplySeverity(out), map[string]any{
		"cluster": cluster, "namespace": out.Namespace, "kind": out.Kind, "pack": out.Pack,
		"enforces": out.Enforces, "violations": out.Violations,
		"acknowledgedViolations": req.AcknowledgeViolations, "objects": out.Objects,
	})
	ok(w, out)
}

// policyApplySeverity is warning for a pack that can refuse workloads or traffic: an
// enforced level, or a default-deny.
func policyApplySeverity(out PolicyApplied) string {
	if out.Enforces != "" || netpolPackDenies(out.Pack) {
		return "warning"
	}
	return ""
}

func (p *KubernetesPlugin) handlePolicyRevert(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	var req RevertRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return
	}
	out, cluster, err := p.policy.svc.Revert(r.Context(), clusterID(r), req)
	if err != nil {
		p.policyFail(w, r, "kubernetes policy revert failed", err, codePolicyRevertFailed,
			"cluster", cluster, "namespace", req.Namespace, "kind", req.Kind)
		return
	}
	p.auditGitOps(r, auditPolicyReverted, "warning", map[string]any{
		"cluster": cluster, "namespace": out.Namespace, "kind": out.Kind, "pack": out.Pack, "deleted": out.Deleted,
	})
	ok(w, out)
}

// policyFail logs the real error and answers with the code that names it.
func (p *KubernetesPlugin) policyFail(w http.ResponseWriter, r *http.Request, msg string, err error, fallback string, args ...any) {
	p.logErr(msg, err, args...)
	var access *gitopsAccessError
	switch {
	case errors.Is(err, errPolicyBadNamespace):
		fail(w, http.StatusBadRequest, codePolicyInvalidNamespace)
	case errors.Is(err, errPolicyUnknownPack):
		fail(w, http.StatusBadRequest, codePolicyUnknownPack)
	case errors.Is(err, errPolicyBadLevel), errors.Is(err, errPolicyBadVersion):
		fail(w, http.StatusBadRequest, codePolicyInvalidLevel)
	case errors.Is(err, errPolicyBadParams):
		fail(w, http.StatusBadRequest, codePolicyInvalidParams)
	case errors.Is(err, errPolicySystemNamespace):
		fail(w, http.StatusConflict, codePolicySystemNamespace)
	case errors.Is(err, errPolicyUnacknowledged):
		fail(w, http.StatusConflict, codePolicyUnacknowledged)
	case errors.Is(err, errPolicyPreviewStale):
		fail(w, http.StatusConflict, codePolicyPreviewStale)
	case errors.Is(err, errPolicyConflict):
		fail(w, http.StatusConflict, codePolicyConflict)
	case errors.Is(err, errPolicyForeignObject):
		fail(w, http.StatusConflict, codePolicyForeignObject)
	case errors.Is(err, errPolicyNotAssigned):
		fail(w, http.StatusNotFound, codePolicyNotAssigned)
	case errors.Is(err, errPolicyVersionUnknown):
		failCause(w, r, http.StatusBadGateway, codePolicyVersionUnknown, err)
	case errors.As(err, &access):
		// The cluster's RBAC refused, not McHarbor's: the detail names the verb and resource.
		failCause(w, r, http.StatusBadGateway, codePolicyClusterForbidden, access)
	case errors.Is(err, ErrNoClusters), errors.Is(err, errClusterNotFound), errors.Is(err, ErrNotACluster):
		fail(w, http.StatusNotFound, codeClusterNotFound)
	case apierrors.IsNotFound(err):
		fail(w, http.StatusNotFound, codeNotFound)
	default:
		failCause(w, r, http.StatusInternalServerError, fallback, err)
	}
}
