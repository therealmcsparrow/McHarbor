// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
)

// GitOps actions through the Kubernetes API, with the cluster's existing credential.
// Every body is built by a pure function below so a golden test pins its exact bytes.

// Annotation keys the controllers watch (facts F3 and G2).
const (
	argoRefreshAnnotation   = "argocd.argoproj.io/refresh"
	fluxReconcileAnnotation = "reconcile.fluxcd.io/requestedAt"
	gitopsFieldManager      = "mcharbor"
)

// Action refusals the handler maps to their own codes.
var (
	errGitOpsBadName          = errors.New("kubernetes: namespace or name is not a valid Kubernetes name")
	errGitOpsBadKind          = errors.New("kubernetes: kind must be kustomizations or helmreleases")
	errGitOpsBadRevision      = errors.New("kubernetes: revision is not a valid Git revision, tag or chart version")
	errGitOpsBadRevisions     = errors.New("kubernetes: a multi-source application takes one revision per source in revisions, and a single-source one takes revision")
	errGitOpsOperationRunning = errors.New("kubernetes: another Argo CD operation is already in progress")
	errGitOpsConflict         = errors.New("kubernetes: the application changed while the sync was being requested")
	errGitOpsDeleting         = errors.New("kubernetes: the application is being deleted")
)

// reRevision is a branch, tag, commit SHA or chart version. Empty means "the target
// revision the application already names".
var reRevision = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/@:+-]{0,254}$`)

// validateObjectRef refuses a namespace or name the API server would refuse anyway, before
// either reaches a request path.
func validateObjectRef(namespace, name string) error {
	if len(validation.IsDNS1123Label(namespace)) > 0 || len(validation.IsDNS1123Subdomain(name)) > 0 {
		return errGitOpsBadName
	}
	return nil
}

// validateRevision accepts an empty revision or one reRevision matches.
func validateRevision(revision string) error {
	if revision == "" || (reRevision.MatchString(revision) && !strings.Contains(revision, "..")) {
		return nil
	}
	return errGitOpsBadRevision
}

// validateRevisions checks a per-source list: every entry present and well formed.
func validateRevisions(revisions []string) error {
	for _, r := range revisions {
		if r == "" {
			return errGitOpsBadRevisions
		}
		if err := validateRevision(r); err != nil {
			return err
		}
	}
	return nil
}

// checkRevisionShape matches the request to the application: `revision` only for a
// single-source application, `revisions` (one per source) only for a multi-source one.
func checkRevisionShape(sourceCount int, revision string, revisions []string) error {
	multi := sourceCount > 0
	switch {
	case multi && revision != "":
		return errGitOpsBadRevisions
	case len(revisions) > 0 && (!multi || len(revisions) != sourceCount):
		return errGitOpsBadRevisions
	}
	return nil
}

// specSourceCount is the length of spec.sources; 0 means a single-source application.
func specSourceCount(obj map[string]any) int {
	sources, _, _ := unstructured.NestedSlice(obj, "spec", "sources")
	return len(sources)
}

// --- patch bodies -----------------------------------------------------------

type annotationPatch struct {
	Metadata struct {
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
}

// refreshPatch asks Argo CD to compare again; hard also drops its manifest cache (F3).
func refreshPatch(hard bool) []byte {
	mode := "normal"
	if hard {
		mode = "hard"
	}
	var p annotationPatch
	p.Metadata.Annotations = map[string]string{argoRefreshAnnotation: mode}
	return mustJSON(p)
}

// reconcilePatch asks Flux to reconcile now. The value must differ from the last one
// handled, so it carries nanoseconds (G2).
func reconcilePatch(now time.Time) []byte {
	var p annotationPatch
	p.Metadata.Annotations = map[string]string{fluxReconcileAnnotation: now.UTC().Format(time.RFC3339Nano)}
	return mustJSON(p)
}

// suspendPatch sets spec.suspend (G3).
func suspendPatch(suspend bool) []byte {
	return mustJSON(map[string]any{"spec": map[string]any{"suspend": suspend}})
}

type jsonPatchOp struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

type argoSyncOperation struct {
	InitiatedBy struct {
		Username string `json:"username"`
	} `json:"initiatedBy"`
	Info []argoInfo   `json:"info"`
	Sync argoSyncSpec `json:"sync"`
}

type argoInfo struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type argoSyncSpec struct {
	Revision  string   `json:"revision,omitempty"`
	Revisions []string `json:"revisions,omitempty"`
	Prune     bool     `json:"prune"`
}

// syncPatch writes the top-level `operation` Argo CD's controller picks up (F4). The
// `test` op is the resourceVersion precondition: it fails when the application changed
// after it was read with no operation, so two syncs cannot race. A multi-source
// application takes one revision per source in `revisions`, never `revision`.
func syncPatch(resourceVersion, username, revision string, revisions []string, prune bool) []byte {
	var op argoSyncOperation
	op.InitiatedBy.Username = username
	op.Info = []argoInfo{{Name: "Initiated from", Value: "McHarbor"}}
	op.Sync = argoSyncSpec{Revision: revision, Revisions: revisions, Prune: prune}
	return mustJSON([]jsonPatchOp{
		{Op: "test", Path: "/metadata/resourceVersion", Value: resourceVersion},
		{Op: "add", Path: "/operation", Value: op},
	})
}

// mustJSON marshals a value built from strings, bools and maps of them, which cannot fail.
func mustJSON(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return raw
}

// --- actions ----------------------------------------------------------------

// patch resolves gr, then applies body to one object.
func (s *gitopsService) patch(ctx context.Context, clusterID string, gr groupResource, namespace, name string, pt types.PatchType, body []byte) (string, error) {
	if err := validateObjectRef(namespace, name); err != nil {
		return "", err
	}
	c, resolved, err := s.client(ctx, clusterID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	gvr, found, err := resolveGVR(c.disc, gr)
	if err != nil {
		return resolved, err
	}
	if !found {
		return resolved, errGitOpsNotInstalled
	}
	_, err = c.dyn.Resource(gvr).Namespace(namespace).Patch(ctx, name, pt, body, metav1.PatchOptions{FieldManager: gitopsFieldManager})
	s.invalidate(resolved)
	if err != nil {
		return resolved, accessError(fmt.Errorf("patching %s %s/%s: %w", gr, namespace, name, err), "patch", gr)
	}
	return resolved, nil
}

// ArgoRefresh sets the refresh annotation on one Application.
func (s *gitopsService) ArgoRefresh(ctx context.Context, clusterID, namespace, name string, hard bool) (string, error) {
	return s.patch(ctx, clusterID, argoApplications, namespace, name, types.MergePatchType, refreshPatch(hard))
}

// FluxReconcile requests a reconcile of one Kustomization or HelmRelease.
func (s *gitopsService) FluxReconcile(ctx context.Context, clusterID, kind, namespace, name string) (string, error) {
	gr, ok := fluxKinds[kind]
	if !ok {
		return "", errGitOpsBadKind
	}
	return s.patch(ctx, clusterID, gr, namespace, name, types.MergePatchType, reconcilePatch(s.now()))
}

// FluxSuspend sets or clears spec.suspend.
func (s *gitopsService) FluxSuspend(ctx context.Context, clusterID, kind, namespace, name string, suspend bool) (string, error) {
	gr, ok := fluxKinds[kind]
	if !ok {
		return "", errGitOpsBadKind
	}
	return s.patch(ctx, clusterID, gr, namespace, name, types.MergePatchType, suspendPatch(suspend))
}

// ArgoSyncKubernetes requests a sync by writing `operation` straight to the API server.
// It applies Argo CD's own "one operation at a time" rule and refuses a deleting
// application, but not Argo CD's RBAC, sync windows or source checks: McHarbor's key
// stands in for those on this path, and the dialog says so.
func (s *gitopsService) ArgoSyncKubernetes(ctx context.Context, clusterID, namespace, name, username, revision string, revisions []string, prune bool) (string, error) {
	if err := validateObjectRef(namespace, name); err != nil {
		return "", err
	}
	if err := validateRevision(revision); err != nil {
		return "", err
	}
	if err := validateRevisions(revisions); err != nil {
		return "", err
	}
	c, resolved, err := s.client(ctx, clusterID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	obj, gvr, err := s.getObject(ctx, c, argoApplications, namespace, name)
	if err != nil {
		return resolved, err
	}
	if obj.GetDeletionTimestamp() != nil {
		return resolved, errGitOpsDeleting
	}
	if op, ok := obj.Object["operation"]; ok && op != nil {
		return resolved, errGitOpsOperationRunning
	}
	if err := checkRevisionShape(specSourceCount(obj.Object), revision, revisions); err != nil {
		return resolved, err
	}
	body := syncPatch(obj.GetResourceVersion(), username, revision, revisions, prune)
	_, err = c.dyn.Resource(gvr).Namespace(namespace).Patch(ctx, name, types.JSONPatchType, body, metav1.PatchOptions{FieldManager: gitopsFieldManager})
	s.invalidate(resolved)
	if err != nil {
		if isPreconditionFailure(err) {
			return resolved, errGitOpsConflict
		}
		return resolved, accessError(fmt.Errorf("requesting sync of %s/%s: %w", namespace, name, err), "patch", argoApplications)
	}
	return resolved, nil
}

// isPreconditionFailure recognises the failed resourceVersion test: the API server
// answers 409 or 422, and client-go's fake tracker returns the JSON patch library's
// "test failed" text.
func isPreconditionFailure(err error) bool {
	return apierrors.IsConflict(err) || apierrors.IsInvalid(err) || strings.Contains(err.Error(), "test failed")
}
