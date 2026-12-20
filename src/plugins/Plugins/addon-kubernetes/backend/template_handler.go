// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Data root and deployment template HTTP layer: parse, validate, call the service, audit,
// respond. The root's read and the template preview ride on kubernetes.view, a create on
// kubernetes.deploy, and setting or clearing a root on kubernetes.data_root.manage, all
// through the manifest's route gate.

// permDeploy is the key a template create is gated on.
const permDeploy = "kubernetes.deploy"

// Routes of this half of the plugin, mirrored by plugin.yaml.
const (
	routeDataRoot           = "/api/kubernetes/data-root"
	routeTemplateDeployment = "/api/kubernetes/templates/deployment"
)

// Codes the routes answer with; the sentences live in i18n/<lang>/deploy.json.
const (
	codeTemplateInvalid      = "err.kubernetes.template_invalid"
	codeTemplateNoNamespace  = "err.kubernetes.template_namespace_missing"
	codeTemplateExists       = "err.kubernetes.template_exists"
	codeTemplateFailed       = "err.kubernetes.template_failed"
	codeDataRootInvalid      = "err.kubernetes.data_root_invalid"
	codeDataRootNodeMissing  = "err.kubernetes.data_root_node_not_found"
	codeDataRootNodeNotReady = "err.kubernetes.data_root_node_not_ready"
	codeDataRootCheck        = "err.kubernetes.data_root_check_failed"
	codeDataRootTimeout      = "err.kubernetes.data_root_check_timeout"
	codeDataRootReadFailed   = "err.kubernetes.data_root_read_failed"
	codeDataRootSaveFailed   = "err.kubernetes.data_root_save_failed"
)

// Audit actions, mirrored by audit_action in plugin.yaml.
const (
	auditDataRootChanged  = "plugin.kubernetes.data_root.changed"
	auditTemplateDeployed = "plugin.kubernetes.template.deployed"
)

// dataRootCheckBudget bounds one root check, including the wait for the Pod.
const dataRootCheckBudget = 2 * time.Minute

// DataRootView is a cluster's root as the API shows it; Set is false when there is none.
type DataRootView struct {
	Set         bool   `json:"set"`
	ClusterID   string `json:"clusterId,omitempty"`
	Root        string `json:"root,omitempty"`
	Node        string `json:"node,omitempty"`
	Hostname    string `json:"hostname,omitempty"`
	ValidatedAt string `json:"validatedAt,omitempty"`
	ValidatedBy string `json:"validatedBy,omitempty"`
}

// DataRootRequest sets a root, which the request's node must be able to write, or clears it
// when Root is empty. Namespace and Image say where and with what the check Pod runs.
type DataRootRequest struct {
	Root      string `json:"root"`
	Node      string `json:"node"`
	Namespace string `json:"namespace,omitempty"`
	Image     string `json:"image,omitempty"`
}

func viewOf(b RootBinding) DataRootView {
	return DataRootView{
		Set: true, ClusterID: b.ClusterID, Root: b.Root, Node: b.Node,
		Hostname: b.Hostname, ValidatedAt: b.ValidatedAt, ValidatedBy: b.ValidatedBy,
	}
}

// initDataRoot creates the roots table.
func (p *KubernetesPlugin) initDataRoot(ctx context.Context) error {
	store := &dataRootStore{db: p.host.DB}
	if err := store.ensureSchema(ctx); err != nil {
		return err
	}
	if err := store.purgeOrphans(ctx); err != nil && p.host.Logger != nil {
		p.host.Logger.Warn("kubernetes: purging orphaned data roots failed", "error", err)
	}
	p.dataRoots = store
	return nil
}

// registerTemplateRoutes mounts the data root and template routes; each is declared in plugin.yaml.
func (p *KubernetesPlugin) registerTemplateRoutes(reg plugin.Registry) {
	reg.Protected(http.MethodGet, "/api/kubernetes/data-root", p.handleDataRoot)
	reg.Protected(http.MethodPut, "/api/kubernetes/data-root", p.handleSetDataRoot)
	reg.Protected(http.MethodPost, "/api/kubernetes/templates/deployment/preview", p.handleTemplatePreview)
	reg.Protected(http.MethodPost, "/api/kubernetes/templates/deployment", p.handleTemplateDeploy)
}

// rootOf returns the cluster's root, or nil when none is set.
func (p *KubernetesPlugin) rootOf(ctx context.Context, cluster string) (*RootBinding, error) {
	b, err := p.dataRoots.get(ctx, cluster)
	if errors.Is(err, errDataRootNotSet) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (p *KubernetesPlugin) handleDataRoot(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	cluster, err := p.pool.ResolveClusterID(r.Context(), clusterID(r))
	if err != nil {
		p.templateFail(w, r, "kubernetes data root read failed", err, codeDataRootReadFailed)
		return
	}
	b, err := p.rootOf(r.Context(), cluster)
	if err != nil {
		p.templateFail(w, r, "kubernetes data root read failed", err, codeDataRootReadFailed, "cluster", cluster)
		return
	}
	if b == nil {
		ok(w, DataRootView{ClusterID: cluster})
		return
	}
	ok(w, viewOf(*b))
}

func (p *KubernetesPlugin) handleSetDataRoot(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	user := auth.RequireAuth(r)
	var req DataRootRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return
	}
	cluster, err := p.pool.ResolveClusterID(r.Context(), clusterID(r))
	if err != nil {
		p.templateFail(w, r, "kubernetes data root save failed", err, codeDataRootSaveFailed)
		return
	}
	before, err := p.rootOf(r.Context(), cluster)
	if err != nil {
		p.templateFail(w, r, "kubernetes data root save failed", err, codeDataRootSaveFailed, "cluster", cluster)
		return
	}
	previous := ""
	if before != nil {
		previous = before.Root
	}
	if strings.TrimSpace(req.Root) == "" {
		if err := p.dataRoots.remove(r.Context(), cluster); err != nil {
			p.templateFail(w, r, "kubernetes data root clear failed", err, codeDataRootSaveFailed, "cluster", cluster)
			return
		}
		p.auditGitOps(r, auditDataRootChanged, "warning", map[string]any{"cluster": cluster, "previousRoot": previous, "root": ""})
		ok(w, DataRootView{ClusterID: cluster})
		return
	}
	root, err := cleanDataRoot(req.Root)
	if err != nil {
		p.templateFail(w, r, "kubernetes data root refused", err, codeDataRootInvalid, "cluster", cluster)
		return
	}
	cs, err := p.pool.Get(r.Context(), cluster)
	if err != nil {
		p.templateFail(w, r, "kubernetes data root check failed", err, codeDataRootCheck, "cluster", cluster)
		return
	}
	probe := prober{cs: cs, logf: p.logWarn}
	ctx, cancel := context.WithTimeout(r.Context(), dataRootCheckBudget)
	defer cancel()
	res, err := probe.Validate(ctx, probeRequest{
		Root: root, Node: strings.TrimSpace(req.Node),
		Namespace: defaulted(strings.TrimSpace(req.Namespace), probeNamespace),
		Image:     defaulted(strings.TrimSpace(req.Image), defaultProbeImage),
	})
	if err != nil {
		p.templateFail(w, r, "kubernetes data root check failed", err, codeDataRootCheck, "cluster", cluster, "node", req.Node)
		return
	}
	binding := RootBinding{ClusterID: cluster, Root: root, Node: res.Node, Hostname: res.Hostname}
	if user != nil {
		binding.ValidatedBy = user.Username
	}
	if err := p.dataRoots.put(r.Context(), binding); err != nil {
		p.templateFail(w, r, "kubernetes data root save failed", err, codeDataRootSaveFailed, "cluster", cluster)
		return
	}
	p.auditGitOps(r, auditDataRootChanged, "warning", map[string]any{
		"cluster": cluster, "previousRoot": previous, "root": root, "node": res.Node,
	})
	stored, err := p.dataRoots.get(r.Context(), cluster)
	if err != nil {
		p.templateFail(w, r, "kubernetes data root read failed", err, codeDataRootReadFailed, "cluster", cluster)
		return
	}
	ok(w, viewOf(stored))
}

// defaulted returns v, or fallback when v is empty.
func defaulted(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// logWarn is the prober's logging seam.
func (p *KubernetesPlugin) logWarn(msg string, args ...any) {
	if p.host.Logger != nil {
		p.host.Logger.Warn(msg, args...)
	}
}

// templateRequest decodes and checks a template body and finds the cluster's root.
func (p *KubernetesPlugin) templateRequest(w http.ResponseWriter, r *http.Request, msg string) (TemplateSpec, string, *RootBinding, bool) {
	var in TemplateSpec
	if err := decodeBody(r, &in); err != nil {
		fail(w, http.StatusBadRequest, codeBadRequest)
		return in, "", nil, false
	}
	spec, err := normalizeTemplate(in)
	if err != nil {
		p.templateFail(w, r, msg, err, codeTemplateInvalid)
		return in, "", nil, false
	}
	cluster, err := p.pool.ResolveClusterID(r.Context(), clusterID(r))
	if err != nil {
		p.templateFail(w, r, msg, err, codeTemplateFailed)
		return spec, "", nil, false
	}
	root, err := p.rootOf(r.Context(), cluster)
	if err != nil {
		p.templateFail(w, r, msg, err, codeTemplateFailed, "cluster", cluster)
		return spec, cluster, nil, false
	}
	return spec, cluster, root, true
}

func (p *KubernetesPlugin) handleTemplatePreview(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	spec, cluster, root, good := p.templateRequest(w, r, "kubernetes template preview failed")
	if !good {
		return
	}
	out, err := describeTemplate(spec, root)
	if err != nil {
		p.templateFail(w, r, "kubernetes template preview failed", err, codeTemplateFailed, "cluster", cluster)
		return
	}
	ok(w, out)
}

func (p *KubernetesPlugin) handleTemplateDeploy(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	spec, cluster, root, good := p.templateRequest(w, r, "kubernetes template deploy failed")
	if !good {
		return
	}
	cs, err := p.pool.Get(r.Context(), cluster)
	if err != nil {
		p.templateFail(w, r, "kubernetes template deploy failed", err, codeTemplateFailed, "cluster", cluster)
		return
	}
	out, err := deployTemplate(r.Context(), cs, spec, root)
	if err != nil {
		p.templateFail(w, r, "kubernetes template deploy failed", err, codeTemplateFailed,
			"cluster", cluster, "namespace", spec.Namespace, "name", spec.Name)
		return
	}
	// The environment values are left out of the row: they may carry secrets.
	severity := ""
	if out.Storage == "dataRoot" {
		severity = "warning"
	}
	p.auditGitOps(r, auditTemplateDeployed, severity, map[string]any{
		"cluster": cluster, "template": templateKindDeployment, "namespace": spec.Namespace, "name": spec.Name,
		"image": spec.Image, "storage": out.Storage, "dataPath": out.DataPath, "node": out.Node,
		"storageSize": spec.StorageSize, "objects": out.Objects, "envCount": len(spec.Env),
	})
	ok(w, out)
}

// templateFail logs the real error and answers with the code that names it.
func (p *KubernetesPlugin) templateFail(w http.ResponseWriter, r *http.Request, msg string, err error, fallback string, args ...any) {
	p.logErr(msg, err, args...)
	switch {
	case errors.Is(err, errTemplateInvalid):
		failCause(w, r, http.StatusBadRequest, codeTemplateInvalid, err)
	case errors.Is(err, errTemplateNoNamespace):
		failCause(w, r, http.StatusConflict, codeTemplateNoNamespace, err)
	case errors.Is(err, errTemplateExists):
		failCause(w, r, http.StatusConflict, codeTemplateExists, err)
	case errors.Is(err, errDataRootInvalid), errors.Is(err, errProbeBadInput):
		failCause(w, r, http.StatusBadRequest, codeDataRootInvalid, err)
	case errors.Is(err, errProbeNodeNotFound):
		failCause(w, r, http.StatusNotFound, codeDataRootNodeMissing, err)
	case errors.Is(err, errProbeNodeNotReady):
		failCause(w, r, http.StatusConflict, codeDataRootNodeNotReady, err)
	case errors.Is(err, errProbeTimeout):
		failCause(w, r, http.StatusGatewayTimeout, codeDataRootTimeout, err)
	case errors.Is(err, errProbeFailed):
		failCause(w, r, http.StatusConflict, codeDataRootCheck, err)
	case errors.Is(err, ErrNoClusters), errors.Is(err, errClusterNotFound), errors.Is(err, ErrNotACluster):
		fail(w, http.StatusNotFound, codeClusterNotFound)
	case apierrors.IsForbidden(err):
		failCause(w, r, http.StatusBadGateway, codePolicyClusterForbidden, err)
	default:
		failCause(w, r, http.StatusInternalServerError, fallback, err)
	}
}
