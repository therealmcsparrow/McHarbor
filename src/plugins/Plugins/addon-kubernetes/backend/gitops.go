// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// GitOps view: Argo CD Applications and Flux Kustomizations and HelmReleases, read
// live through the cluster's own credential with the dynamic client. None of these
// CRDs is compiled in; each group's served version is resolved through discovery, so a
// cluster without Argo CD or Flux is an empty state rather than an error.

// gitopsCacheTTL is how long one cluster's list is served from memory. The page polls,
// and every poll would otherwise be a discovery round plus a cluster-wide list.
const gitopsCacheTTL = 15 * time.Second

// gitopsMaxPages bounds one list at gitopsPageSize * gitopsMaxPages objects.
const (
	gitopsPageSize = 500
	gitopsMaxPages = 10
)

// groupResource names a CRD by group and plural resource, without a version.
type groupResource struct {
	group    string
	resource string
}

// String is the `resource.group` form kubectl and RBAC messages use.
func (g groupResource) String() string { return g.resource + "." + g.group }

var (
	argoApplications    = groupResource{group: "argoproj.io", resource: "applications"}
	fluxKustomizations  = groupResource{group: "kustomize.toolkit.fluxcd.io", resource: "kustomizations"}
	fluxHelmReleases    = groupResource{group: "helm.toolkit.fluxcd.io", resource: "helmreleases"}
	fluxGitRepositories = groupResource{group: "source.toolkit.fluxcd.io", resource: "gitrepositories"}
	fluxOCIRepositories = groupResource{group: "source.toolkit.fluxcd.io", resource: "ocirepositories"}
	fluxBuckets         = groupResource{group: "source.toolkit.fluxcd.io", resource: "buckets"}
	fluxHelmCharts      = groupResource{group: "source.toolkit.fluxcd.io", resource: "helmcharts"}
)

// fluxKinds is the allow-list for the {kind} route segment; nothing else reaches the
// dynamic client from a URL.
var fluxKinds = map[string]groupResource{
	"kustomizations": fluxKustomizations,
	"helmreleases":   fluxHelmReleases,
}

// fluxSourceKinds maps a sourceRef kind to the source resource whose artifact revision
// a Kustomization is compared against. ExternalArtifact is left out: it sits behind a
// feature gate and its status shape was not verified.
var fluxSourceKinds = map[string]groupResource{
	"GitRepository": fluxGitRepositories,
	"OCIRepository": fluxOCIRepositories,
	"Bucket":        fluxBuckets,
}

// groupDiscovery is the slice of the discovery client the resolver needs, so a test can
// hand in client-go's fake discovery.
type groupDiscovery interface {
	ServerGroups() (*metav1.APIGroupList, error)
	ServerResourcesForGroupVersion(groupVersion string) (*metav1.APIResourceList, error)
}

// gitopsClient is one cluster's dynamic client plus its discovery.
type gitopsClient struct {
	dyn  dynamic.Interface
	disc groupDiscovery
}

// memoDiscovery answers each discovery question once per request: a Flux read resolves
// six resources, and each would otherwise repeat the group list round trip.
type memoDiscovery struct {
	next      groupDiscovery
	groups    *metav1.APIGroupList
	groupsErr error
	asked     bool
	resources map[string]*metav1.APIResourceList
	errs      map[string]error
}

func newMemoDiscovery(next groupDiscovery) *memoDiscovery {
	return &memoDiscovery{next: next, resources: map[string]*metav1.APIResourceList{}, errs: map[string]error{}}
}

func (m *memoDiscovery) ServerGroups() (*metav1.APIGroupList, error) {
	if !m.asked {
		m.groups, m.groupsErr = m.next.ServerGroups()
		m.asked = true
	}
	return m.groups, m.groupsErr
}

func (m *memoDiscovery) ServerResourcesForGroupVersion(gv string) (*metav1.APIResourceList, error) {
	if err, ok := m.errs[gv]; ok {
		return nil, err
	}
	if list, ok := m.resources[gv]; ok {
		return list, nil
	}
	list, err := m.next.ServerResourcesForGroupVersion(gv)
	if err != nil {
		m.errs[gv] = err
		return nil, err
	}
	m.resources[gv] = list
	return list, nil
}

// client resolves the cluster and wraps its discovery for one request.
func (s *gitopsService) client(ctx context.Context, clusterID string) (gitopsClient, string, error) {
	c, resolved, err := s.clients(ctx, clusterID)
	if err != nil {
		return gitopsClient{}, "", err
	}
	c.disc = newMemoDiscovery(c.disc)
	return c, resolved, nil
}

// gitopsAccessError is a refusal from the cluster's own RBAC. It names the verb and the
// resource the credential lacks, and is shown as such rather than retried another way.
type gitopsAccessError struct {
	Verb     string
	Resource string
	err      error
}

func (e *gitopsAccessError) Error() string {
	return fmt.Sprintf("the cluster credential may not %s %s", e.Verb, e.Resource)
}

func (e *gitopsAccessError) Unwrap() error { return e.err }

// errGitOpsNotInstalled marks a cluster that does not serve the CRD an action names.
var errGitOpsNotInstalled = errors.New("kubernetes: the GitOps controller is not installed on this cluster")

// accessError turns a Forbidden from the API server into a gitopsAccessError.
func accessError(err error, verb string, gr groupResource) error {
	if apierrors.IsForbidden(err) {
		return &gitopsAccessError{Verb: verb, Resource: gr.String(), err: err}
	}
	return err
}

// resolveGVR finds the served version of gr, preferring the group's preferred version.
// found is false when the group or the resource is not served.
func resolveGVR(disc groupDiscovery, gr groupResource) (schema.GroupVersionResource, bool, error) {
	groups, err := disc.ServerGroups()
	if err != nil {
		if apierrors.IsForbidden(err) {
			return schema.GroupVersionResource{}, false, &gitopsAccessError{Verb: "get", Resource: "API discovery", err: err}
		}
		return schema.GroupVersionResource{}, false, fmt.Errorf("discovering API groups: %w", err)
	}
	for _, g := range groups.Groups {
		if g.Name != gr.group {
			continue
		}
		versions := make([]string, 0, len(g.Versions))
		if g.PreferredVersion.Version != "" {
			versions = append(versions, g.PreferredVersion.Version)
		}
		for _, v := range g.Versions {
			if v.Version != g.PreferredVersion.Version {
				versions = append(versions, v.Version)
			}
		}
		for _, v := range versions {
			list, err := disc.ServerResourcesForGroupVersion(gr.group + "/" + v)
			if err != nil {
				if apierrors.IsNotFound(err) {
					continue
				}
				return schema.GroupVersionResource{}, false, accessError(fmt.Errorf("discovering %s/%s: %w", gr.group, v, err), "get", gr)
			}
			for _, r := range list.APIResources {
				if r.Name == gr.resource {
					return schema.GroupVersionResource{Group: gr.group, Version: v, Resource: gr.resource}, true, nil
				}
			}
		}
		return schema.GroupVersionResource{}, false, nil
	}
	return schema.GroupVersionResource{}, false, nil
}

// listAll lists every object of gvr in every namespace, page by page, up to the cap.
func listAll(ctx context.Context, dyn dynamic.Interface, gvr schema.GroupVersionResource) ([]unstructured.Unstructured, error) {
	var out []unstructured.Unstructured
	cont := ""
	for range gitopsMaxPages {
		list, err := dyn.Resource(gvr).Namespace(metav1.NamespaceAll).List(ctx, metav1.ListOptions{Limit: gitopsPageSize, Continue: cont})
		if err != nil {
			return nil, accessError(fmt.Errorf("listing %s: %w", gvr.Resource, err), "list", groupResource{group: gvr.Group, resource: gvr.Resource})
		}
		out = append(out, list.Items...)
		cont = list.GetContinue()
		if cont == "" {
			break
		}
	}
	return out, nil
}

// --- Argo CD ----------------------------------------------------------------

// ArgoOperation is the last operation Argo CD recorded on an application.
type ArgoOperation struct {
	Phase      string `json:"phase"`
	Message    string `json:"message,omitempty"`
	StartedAt  string `json:"startedAt,omitempty"`
	FinishedAt string `json:"finishedAt,omitempty"`
}

// ArgoResource is one entry of status.resources, the per-resource sync state.
type ArgoResource struct {
	Group           string `json:"group"`
	Version         string `json:"version"`
	Kind            string `json:"kind"`
	Namespace       string `json:"namespace"`
	Name            string `json:"name"`
	Status          string `json:"status"`
	Health          string `json:"health,omitempty"`
	HealthMessage   string `json:"healthMessage,omitempty"`
	Hook            bool   `json:"hook,omitempty"`
	RequiresPruning bool   `json:"requiresPruning,omitempty"`
}

// ArgoApplication is one row of the Argo CD tab.
type ArgoApplication struct {
	Namespace        string         `json:"namespace"`
	Name             string         `json:"name"`
	Project          string         `json:"project"`
	RepoURL          string         `json:"repoUrl"`
	Path             string         `json:"path,omitempty"`
	Chart            string         `json:"chart,omitempty"`
	TargetRevision   string         `json:"targetRevision,omitempty"`
	SourceCount      int            `json:"sourceCount"`
	SyncStatus       string         `json:"syncStatus"`
	SyncRevision     string         `json:"syncRevision,omitempty"`
	HealthStatus     string         `json:"healthStatus"`
	HealthMessage    string         `json:"healthMessage,omitempty"`
	AutoSync         bool           `json:"autoSync"`
	OperationRunning bool           `json:"operationRunning"`
	Deleting         bool           `json:"deleting,omitempty"`
	LastOperation    *ArgoOperation `json:"lastOperation,omitempty"`
	DriftCount       int            `json:"driftCount"`
	PruneCount       int            `json:"pruneCount"`
}

// ArgoApplicationDetail adds the resources a drawer lists: the out-of-sync ones and the
// live-only extras that would be pruned, never hooks.
type ArgoApplicationDetail struct {
	ArgoApplication
	Drift []ArgoResource `json:"drift"`
}

// GitOpsDenied names what the cluster credential may not do.
type GitOpsDenied struct {
	Verb     string `json:"verb"`
	Resource string `json:"resource"`
}

// ArgoList is the Argo CD tab's payload. Installed false is the "not installed" empty
// state; Denied set is the "credential lacks this" state.
type ArgoList struct {
	Cluster      string            `json:"cluster"`
	Installed    bool              `json:"installed"`
	Denied       *GitOpsDenied     `json:"denied,omitempty"`
	Applications []ArgoApplication `json:"applications"`
}

// argoApplicationOf maps one Application object. The drift split follows the fact
// check: hooks are never drift, and requiresPruning (live-only extras) is counted apart
// from OutOfSync.
func argoApplicationOf(obj map[string]any) ArgoApplicationDetail {
	app := ArgoApplication{
		Namespace:      nestedString(obj, "metadata", "namespace"),
		Name:           nestedString(obj, "metadata", "name"),
		Project:        nestedString(obj, "spec", "project"),
		SyncStatus:     orDefault(nestedString(obj, "status", "sync", "status"), "Unknown"),
		SyncRevision:   nestedString(obj, "status", "sync", "revision"),
		HealthStatus:   orDefault(nestedString(obj, "status", "health", "status"), "Unknown"),
		HealthMessage:  nestedString(obj, "status", "health", "message"),
		Deleting:       nestedString(obj, "metadata", "deletionTimestamp") != "",
		SourceCount:    1,
		RepoURL:        nestedString(obj, "spec", "source", "repoURL"),
		Path:           nestedString(obj, "spec", "source", "path"),
		Chart:          nestedString(obj, "spec", "source", "chart"),
		TargetRevision: nestedString(obj, "spec", "source", "targetRevision"),
	}
	if sources, ok, _ := unstructured.NestedSlice(obj, "spec", "sources"); ok && len(sources) > 0 {
		app.SourceCount = len(sources)
		if first, isMap := sources[0].(map[string]any); isMap {
			app.RepoURL = nestedString(first, "repoURL")
			app.Path = nestedString(first, "path")
			app.Chart = nestedString(first, "chart")
			app.TargetRevision = nestedString(first, "targetRevision")
		}
	}
	if revisions, ok, _ := unstructured.NestedStringSlice(obj, "status", "sync", "revisions"); ok && app.SyncRevision == "" && len(revisions) > 0 {
		app.SyncRevision = revisions[0]
	}
	if automated, ok, _ := unstructured.NestedFieldNoCopy(obj, "spec", "syncPolicy", "automated"); ok && automated != nil {
		app.AutoSync = true
	}
	if op, ok, _ := unstructured.NestedFieldNoCopy(obj, "operation"); ok && op != nil {
		app.OperationRunning = true
	}
	if phase := nestedString(obj, "status", "operationState", "phase"); phase != "" {
		app.LastOperation = &ArgoOperation{
			Phase:      phase,
			Message:    nestedString(obj, "status", "operationState", "message"),
			StartedAt:  nestedString(obj, "status", "operationState", "startedAt"),
			FinishedAt: nestedString(obj, "status", "operationState", "finishedAt"),
		}
		if phase == "Running" || phase == "Terminating" {
			app.OperationRunning = true
		}
	}

	detail := ArgoApplicationDetail{Drift: []ArgoResource{}}
	resources, _, _ := unstructured.NestedSlice(obj, "status", "resources")
	for _, raw := range resources {
		r, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		res := ArgoResource{
			Group:         nestedString(r, "group"),
			Version:       nestedString(r, "version"),
			Kind:          nestedString(r, "kind"),
			Namespace:     nestedString(r, "namespace"),
			Name:          nestedString(r, "name"),
			Status:        nestedString(r, "status"),
			Health:        nestedString(r, "health", "status"),
			HealthMessage: nestedString(r, "health", "message"),
			Hook:          nestedBool(r, "hook"),
		}
		res.RequiresPruning = nestedBool(r, "requiresPruning")
		if res.Hook {
			continue
		}
		switch {
		case res.RequiresPruning:
			app.PruneCount++
		case res.Status == "OutOfSync":
			app.DriftCount++
		default:
			continue
		}
		detail.Drift = append(detail.Drift, res)
	}
	detail.ArgoApplication = app
	return detail
}

// --- Flux -------------------------------------------------------------------

// FluxObject is one Kustomization or HelmRelease row.
type FluxObject struct {
	Kind                  string   `json:"kind"`
	Namespace             string   `json:"namespace"`
	Name                  string   `json:"name"`
	Suspended             bool     `json:"suspended"`
	Ready                 string   `json:"ready"`
	ReadyReason           string   `json:"readyReason,omitempty"`
	ReadyMessage          string   `json:"readyMessage,omitempty"`
	Reconciling           bool     `json:"reconciling"`
	LastAppliedRevision   string   `json:"lastAppliedRevision,omitempty"`
	LastAttemptedRevision string   `json:"lastAttemptedRevision,omitempty"`
	SourceKind            string   `json:"sourceKind,omitempty"`
	SourceNamespace       string   `json:"sourceNamespace,omitempty"`
	SourceName            string   `json:"sourceName,omitempty"`
	SourceRevision        string   `json:"sourceRevision,omitempty"`
	Drifted               string   `json:"drifted,omitempty"`
	Drift                 bool     `json:"drift"`
	DriftReasons          []string `json:"driftReasons"`
}

// FluxList is the Flux tab's payload.
type FluxList struct {
	Cluster            string        `json:"cluster"`
	Installed          bool          `json:"installed"`
	KustomizeInstalled bool          `json:"kustomizeInstalled"`
	HelmInstalled      bool          `json:"helmInstalled"`
	Denied             *GitOpsDenied `json:"denied,omitempty"`
	Items              []FluxObject  `json:"items"`
}

// Drift reasons, as stable codes the UI translates.
const (
	driftNotReady       = "not_ready"
	driftRevisionBehind = "revision_behind"
	driftHelmDrifted    = "helm_drifted"
)

// sourceRevisions maps "Kind/namespace/name" of a Flux source to its artifact revision.
type sourceRevisions map[string]string

func sourceKey(kind, namespace, name string) string { return kind + "/" + namespace + "/" + name }

// fluxObjectOf maps a Kustomization or HelmRelease, given its kind segment.
func fluxObjectOf(kind string, obj map[string]any, sources sourceRevisions) FluxObject {
	f := FluxObject{
		Kind:                  kind,
		Namespace:             nestedString(obj, "metadata", "namespace"),
		Name:                  nestedString(obj, "metadata", "name"),
		Suspended:             nestedBool(obj, "spec", "suspend"),
		LastAppliedRevision:   nestedString(obj, "status", "lastAppliedRevision"),
		LastAttemptedRevision: nestedString(obj, "status", "lastAttemptedRevision"),
		DriftReasons:          []string{},
	}
	ready := condition(obj, "Ready")
	f.Ready, f.ReadyReason, f.ReadyMessage = ready.status, ready.reason, ready.message
	f.Reconciling = condition(obj, "Reconciling").status == "True"

	switch kind {
	case "kustomizations":
		f.SourceKind = nestedString(obj, "spec", "sourceRef", "kind")
		f.SourceName = nestedString(obj, "spec", "sourceRef", "name")
		f.SourceNamespace = orDefault(nestedString(obj, "spec", "sourceRef", "namespace"), f.Namespace)
		f.SourceRevision = sources[sourceKey(f.SourceKind, f.SourceNamespace, f.SourceName)]
		// Git (`<ref>@sha1:<hash>`) and OCI (`<tag>@sha256:<digest>`) revisions share the
		// Kustomization's format, so a string compare is valid here (fact G5).
		if f.SourceRevision != "" && f.LastAppliedRevision != "" && f.SourceRevision != f.LastAppliedRevision {
			f.DriftReasons = append(f.DriftReasons, driftRevisionBehind)
		}
	case "helmreleases":
		f.Drifted = condition(obj, "Drifted").status
		if chartRef := nestedString(obj, "status", "helmChart"); chartRef != "" {
			if ns, name, ok := strings.Cut(chartRef, "/"); ok {
				f.SourceKind, f.SourceNamespace, f.SourceName = "HelmChart", ns, name
				f.SourceRevision = sources[sourceKey("HelmChart", ns, name)]
			}
		} else {
			f.SourceKind = nestedString(obj, "spec", "chartRef", "kind")
			f.SourceName = nestedString(obj, "spec", "chartRef", "name")
			f.SourceNamespace = orDefault(nestedString(obj, "spec", "chartRef", "namespace"), f.Namespace)
		}
		// A HelmRelease revision is a chart version, not a Git revision (fact G5). It is
		// compared only when both sides read as a chart version, so a format nobody
		// verified never turns into false drift.
		if chartVersionsComparable(f.SourceRevision, f.LastAppliedRevision) && f.SourceRevision != f.LastAppliedRevision {
			f.DriftReasons = append(f.DriftReasons, driftRevisionBehind)
		}
		if f.Drifted == "True" {
			f.DriftReasons = append(f.DriftReasons, driftHelmDrifted)
		}
	}
	if f.Ready == "False" {
		f.DriftReasons = append(f.DriftReasons, driftNotReady)
	}
	f.Drift = len(f.DriftReasons) > 0
	return f
}

// reChartVersion is a SemVer chart version, with an optional `+` build suffix.
var reChartVersion = regexp.MustCompile(`^v?\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]+)?$`)

func chartVersionsComparable(a, b string) bool {
	return reChartVersion.MatchString(a) && reChartVersion.MatchString(b)
}

// --- the service ------------------------------------------------------------

// gitopsCached is one cached list with the time it was read.
type gitopsCached struct {
	at   time.Time
	argo *ArgoList
	flux *FluxList
}

// gitopsService reads and acts on GitOps objects. clients resolves a cluster id (empty
// means the default cluster) to its client and the resolved id.
type gitopsService struct {
	clients func(ctx context.Context, clusterID string) (gitopsClient, string, error)
	now     func() time.Time

	mu    sync.Mutex
	cache map[string]gitopsCached
}

func newGitOpsService(clients func(ctx context.Context, clusterID string) (gitopsClient, string, error)) *gitopsService {
	return &gitopsService{clients: clients, now: time.Now, cache: map[string]gitopsCached{}}
}

func (s *gitopsService) cached(key string) (gitopsCached, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.cache[key]
	if !ok || s.now().Sub(c.at) > gitopsCacheTTL {
		return gitopsCached{}, false
	}
	return c, true
}

func (s *gitopsService) store(key string, c gitopsCached) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.at = s.now()
	s.cache[key] = c
}

// invalidate drops a cluster's cached lists after an action, so the next read shows it.
func (s *gitopsService) invalidate(clusterID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, "argo|"+clusterID)
	delete(s.cache, "flux|"+clusterID)
}

// deniedOf reports a gitopsAccessError as the payload's Denied field.
func deniedOf(err error) (*GitOpsDenied, bool) {
	var access *gitopsAccessError
	if errors.As(err, &access) {
		return &GitOpsDenied{Verb: access.Verb, Resource: access.Resource}, true
	}
	return nil, false
}

// ArgoApplications lists every Application on the cluster, from cache when fresh.
func (s *gitopsService) ArgoApplications(ctx context.Context, clusterID string) (ArgoList, error) {
	c, resolved, err := s.client(ctx, clusterID)
	if err != nil {
		return ArgoList{}, err
	}
	if hit, ok := s.cached("argo|" + resolved); ok && hit.argo != nil {
		return *hit.argo, nil
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	out := ArgoList{Cluster: resolved, Applications: []ArgoApplication{}}
	gvr, found, err := resolveGVR(c.disc, argoApplications)
	if err != nil {
		if denied, ok := deniedOf(err); ok {
			out.Installed, out.Denied = true, denied
			return out, nil
		}
		return ArgoList{}, err
	}
	if !found {
		s.store("argo|"+resolved, gitopsCached{argo: &out})
		return out, nil
	}
	out.Installed = true
	items, err := listAll(ctx, c.dyn, gvr)
	if err != nil {
		if denied, ok := deniedOf(err); ok {
			out.Denied = denied
			return out, nil
		}
		return ArgoList{}, err
	}
	for _, item := range items {
		out.Applications = append(out.Applications, argoApplicationOf(item.Object).ArgoApplication)
	}
	sort.Slice(out.Applications, func(i, j int) bool {
		a, b := out.Applications[i], out.Applications[j]
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}
		return a.Name < b.Name
	})
	s.store("argo|"+resolved, gitopsCached{argo: &out})
	return out, nil
}

// ArgoApplication reads one Application fresh, with its drift resources.
func (s *gitopsService) ArgoApplication(ctx context.Context, clusterID, namespace, name string) (ArgoApplicationDetail, error) {
	c, _, err := s.client(ctx, clusterID)
	if err != nil {
		return ArgoApplicationDetail{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	obj, _, err := s.getObject(ctx, c, argoApplications, namespace, name)
	if err != nil {
		return ArgoApplicationDetail{}, err
	}
	return argoApplicationOf(obj.Object), nil
}

// getObject resolves gr and reads one namespaced object.
func (s *gitopsService) getObject(ctx context.Context, c gitopsClient, gr groupResource, namespace, name string) (*unstructured.Unstructured, schema.GroupVersionResource, error) {
	gvr, found, err := resolveGVR(c.disc, gr)
	if err != nil {
		return nil, gvr, err
	}
	if !found {
		return nil, gvr, errGitOpsNotInstalled
	}
	obj, err := c.dyn.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, gvr, accessError(fmt.Errorf("reading %s %s/%s: %w", gr, namespace, name, err), "get", gr)
	}
	return obj, gvr, nil
}

// Flux lists Kustomizations and HelmReleases, with their sources' artifact revisions.
func (s *gitopsService) Flux(ctx context.Context, clusterID string) (FluxList, error) {
	c, resolved, err := s.client(ctx, clusterID)
	if err != nil {
		return FluxList{}, err
	}
	if hit, ok := s.cached("flux|" + resolved); ok && hit.flux != nil {
		return *hit.flux, nil
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	out := FluxList{Cluster: resolved, Items: []FluxObject{}}
	denied := func(err error) (FluxList, error) {
		if d, ok := deniedOf(err); ok {
			out.Installed, out.Denied = true, d
			return out, nil
		}
		return FluxList{}, err
	}

	sources, err := s.fluxSources(ctx, c)
	if err != nil {
		return denied(err)
	}
	for _, kind := range []string{"kustomizations", "helmreleases"} {
		gvr, found, err := resolveGVR(c.disc, fluxKinds[kind])
		if err != nil {
			return denied(err)
		}
		if !found {
			continue
		}
		if kind == "kustomizations" {
			out.KustomizeInstalled = true
		} else {
			out.HelmInstalled = true
		}
		items, err := listAll(ctx, c.dyn, gvr)
		if err != nil {
			return denied(err)
		}
		for _, item := range items {
			out.Items = append(out.Items, fluxObjectOf(kind, item.Object, sources))
		}
	}
	out.Installed = out.KustomizeInstalled || out.HelmInstalled
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if a.Kind != b.Kind {
			return a.Kind > b.Kind
		}
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}
		return a.Name < b.Name
	})
	s.store("flux|"+resolved, gitopsCached{flux: &out})
	return out, nil
}

// fluxSources lists every served source kind once and indexes its artifact revision.
func (s *gitopsService) fluxSources(ctx context.Context, c gitopsClient) (sourceRevisions, error) {
	out := sourceRevisions{}
	kinds := map[string]groupResource{"HelmChart": fluxHelmCharts}
	for k, gr := range fluxSourceKinds {
		kinds[k] = gr
	}
	for kind, gr := range kinds {
		gvr, found, err := resolveGVR(c.disc, gr)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		items, err := listAll(ctx, c.dyn, gvr)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if rev := nestedString(item.Object, "status", "artifact", "revision"); rev != "" {
				out[sourceKey(kind, item.GetNamespace(), item.GetName())] = rev
			}
		}
	}
	return out, nil
}

// --- unstructured helpers ---------------------------------------------------

func nestedString(obj map[string]any, fields ...string) string {
	v, _, _ := unstructured.NestedString(obj, fields...)
	return v
}

func nestedBool(obj map[string]any, fields ...string) bool {
	v, _, _ := unstructured.NestedBool(obj, fields...)
	return v
}

type conditionState struct{ status, reason, message string }

// condition returns status.conditions[type=name], or the zero state.
func condition(obj map[string]any, name string) conditionState {
	conditions, _, _ := unstructured.NestedSlice(obj, "status", "conditions")
	for _, raw := range conditions {
		c, ok := raw.(map[string]any)
		if !ok || nestedString(c, "type") != name {
			continue
		}
		return conditionState{status: nestedString(c, "status"), reason: nestedString(c, "reason"), message: nestedString(c, "message")}
	}
	return conditionState{}
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
