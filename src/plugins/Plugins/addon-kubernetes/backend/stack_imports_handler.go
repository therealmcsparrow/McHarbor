// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// initStackImports prepares the imported-stack table and the applier.
func (p *KubernetesPlugin) initStackImports(ctx context.Context) error {
	store := &stackImportStore{db: p.host.DB}
	if err := store.ensureSchema(ctx); err != nil {
		return err
	}
	p.stackImports = store
	p.stackApply = clusterStackApplier{pool: p.pool, dyn: newDynamicClients(p.pool)}
	return nil
}

// registerStackImportRoutes mounts the stack-import routes; each is declared in plugin.yaml.
func (p *KubernetesPlugin) registerStackImportRoutes(reg plugin.Registry) {
	reg.Protected(http.MethodPost, "/api/kubernetes/stacks/import", p.handleStackImport)
	reg.Protected(http.MethodGet, "/api/kubernetes/stack-imports", p.handleStackImportList)
	reg.Protected(http.MethodPost, "/api/kubernetes/stack-imports/{id}/apply", p.handleStackImportApply)
	reg.Protected(http.MethodDelete, "/api/kubernetes/stack-imports/{id}", p.handleStackImportRemove)
}

// stackImportRequest is the stack-import capability's body as the host importer sends it: the
// manifests as read, the namespace and cluster the operator chose, and where the stack came from.
type stackImportRequest struct {
	Name      string `json:"name"`
	Content   string `json:"content"`
	Namespace string `json:"namespace"`
	Target    string `json:"target"`
	Origin    string `json:"origin"`
}

// stackImportError answers a stack import failure with its code; a refusal carries its reason.
func (p *KubernetesPlugin) stackImportError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	switch {
	case errors.Is(err, errStackImportInvalid):
		failCause(w, r, http.StatusBadRequest, codeStackImportInvalid, err)
	case errors.Is(err, errStackImportExists):
		failCause(w, r, http.StatusConflict, codeStackImportExists, err)
	case errors.Is(err, errStackImportNotFound):
		fail(w, http.StatusNotFound, codeStackImportNotFound)
	case errors.Is(err, errClusterNotFound):
		fail(w, http.StatusNotFound, codeClusterNotFound)
	case p.stackImports == nil:
		failCause(w, r, http.StatusServiceUnavailable, codeStackImportFailed, err)
	default:
		p.logErr(msg, err)
		failCause(w, r, http.StatusInternalServerError, codeStackImportFailed, err)
	}
}

// errStackImportsUnavailable is a call before Init prepared the table.
var errStackImportsUnavailable = errors.New("imported stacks are not available yet")

// handleStackImport records a stack for a cluster and namespace without applying anything: the
// stack-import capability's import route, gated by kubernetes.stacks.manage.
func (p *KubernetesPlugin) handleStackImport(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	if p.stackImports == nil {
		p.stackImportError(w, r, "kubernetes stack import failed", errStackImportsUnavailable)
		return
	}
	var req stackImportRequest
	if err := decodeBody(r, &req); err != nil {
		failCause(w, r, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	cluster := strings.TrimSpace(req.Target)
	if _, err := p.store.get(r.Context(), cluster); err != nil {
		p.stackImportError(w, r, "kubernetes stack import: cluster lookup failed", err)
		return
	}
	user := auth.RequireAuth(r)
	si, err := p.stackImports.create(r.Context(), StackImport{EnvironmentID: r.URL.Query().Get("env"), ClusterID: cluster,
		Namespace: strings.TrimSpace(req.Namespace), Name: strings.TrimSpace(req.Name), Origin: strings.TrimSpace(req.Origin),
		CreatedBy: user.ID}, req.Content)
	if err != nil {
		p.stackImportError(w, r, "kubernetes stack import failed", err)
		return
	}
	p.audit("plugin.kubernetes.stack.imported", map[string]any{
		"entity_type": "kubernetes_stack", "entity_id": si.ID, "entity_name": si.Name, "cluster": si.ClusterID,
		"namespace": si.Namespace, "objects": si.Objects, "environment_id": si.EnvironmentID, "user_id": user.ID,
	})
	ok(w, map[string]string{"ref": si.ID, "name": si.Name})
}

// handleStackImportList lists the recorded stacks, of one cluster with ?cluster=.
func (p *KubernetesPlugin) handleStackImportList(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	if p.stackImports == nil {
		p.stackImportError(w, r, "kubernetes stack import list failed", errStackImportsUnavailable)
		return
	}
	list, err := p.stackImports.list(r.Context(), clusterID(r))
	if err != nil {
		p.stackImportError(w, r, "kubernetes stack import list failed", err)
		return
	}
	ok(w, list)
}

// handleStackImportApply applies a recorded stack to its cluster and namespace, then forgets it.
// A failed apply keeps the record, so the operator can fix the cluster and apply again.
func (p *KubernetesPlugin) handleStackImportApply(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	if p.stackImports == nil || p.stackApply == nil {
		p.stackImportError(w, r, "kubernetes stack apply failed", errStackImportsUnavailable)
		return
	}
	si, manifest, err := p.stackImports.get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		p.stackImportError(w, r, "kubernetes stack apply: read failed", err)
		return
	}
	objs, err := parseStackManifest(manifest, si.Namespace)
	if err != nil {
		p.stackImportError(w, r, "kubernetes stack apply: manifest refused", err)
		return
	}
	if err := p.stackApply.ApplyStack(r.Context(), si.ClusterID, si.Namespace, objs); err != nil {
		p.logErr("kubernetes stack apply failed", err, "cluster", si.ClusterID, "stack", si.Name)
		failCause(w, r, http.StatusBadGateway, codeStackApplyFailed, err)
		return
	}
	if err := p.stackImports.remove(r.Context(), si.ID); err != nil {
		p.logErr("removing an applied imported stack failed", err, "stack", si.ID)
	}
	p.audit("plugin.kubernetes.stack.applied", map[string]any{
		"entity_type": "kubernetes_stack", "entity_id": si.ID, "entity_name": si.Name, "cluster": si.ClusterID,
		"namespace": si.Namespace, "objects": objectNames(objs), "severity": "warning", "environment_id": r.URL.Query().Get("env"),
	})
	okMsg(w, msgStackApplied)
}

// handleStackImportRemove discards a recorded stack; nothing was applied, so the cluster is untouched.
func (p *KubernetesPlugin) handleStackImportRemove(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	if p.stackImports == nil {
		p.stackImportError(w, r, "kubernetes stack import remove failed", errStackImportsUnavailable)
		return
	}
	id := chi.URLParam(r, "id")
	if err := p.stackImports.remove(r.Context(), id); err != nil {
		p.stackImportError(w, r, "kubernetes stack import remove failed", err)
		return
	}
	p.audit("plugin.kubernetes.stack.import_removed", map[string]any{
		"entity_type": "kubernetes_stack", "entity_id": id, "severity": "warning", "environment_id": r.URL.Query().Get("env"),
	})
	okMsg(w, msgStackImportRemoved)
}

// stackImportCommands are the CLI half of the imported stacks: list, apply and discard. The import
// route has no command: only the host importer calls it, with the review's choices.
func stackImportCommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"stack-import", "list"}, Kind: plugin.CLIList, Method: http.MethodGet, Route: "/api/kubernetes/stack-imports",
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{
				{Header: "ID", Path: "id"}, {Header: "NAME", Path: "name"}, {Header: "CLUSTER", Path: "clusterId"},
				{Header: "NAMESPACE", Path: "namespace"}, {Header: "OBJECTS", Path: "objects"}, {Header: "AGE", Path: "createdAt", Format: "age"},
			},
			Short:   "List imported stacks waiting to be applied",
			Long:    "A stack the stack importer read from Portainer is recorded here for the cluster and namespace chosen in the review, and nothing is applied until `stack-import apply`.",
			Example: "mcharbor k8s stack-import list --cluster c1",
		},
		{
			Path: []string{"stack-import", "apply"}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: "/api/kubernetes/stack-imports/{id}/apply",
			Args: []string{"id"}, Needs: permStacksManage, Risk: plugin.RiskDisruptive,
			Short:   "Apply an imported stack to its cluster and namespace, then forget it",
			Long:    "Server-side applies every object with conflicts forced, creating the namespace when it is missing. A failed apply keeps the record.",
			Example: "mcharbor k8s stack-import apply 9f1c2a7e0b3d4c5e6f708192 --yes",
		},
		{
			Path: []string{"stack-import", "delete"}, Kind: plugin.CLIAction, Method: http.MethodDelete, Route: "/api/kubernetes/stack-imports/{id}",
			Args: []string{"id"}, Needs: permStacksManage, Risk: plugin.RiskIrreversible,
			Short:   "Discard an imported stack that was never applied",
			Long:    "Only the record goes; nothing was applied, so the cluster does not change.",
			Example: "mcharbor k8s stack-import delete 9f1c2a7e0b3d4c5e6f708192 --confirm 9f1c2a7e0b3d4c5e6f708192",
		},
	}
}
