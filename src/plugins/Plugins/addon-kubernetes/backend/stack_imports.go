// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/restmapper"
)

// An imported stack is a set of manifests the host's stack importer read from Portainer and
// recorded here through the stack-import capability, with the cluster and namespace the operator
// chose, and applied only when someone applies it explicitly. Nothing touches the cluster on import.

// stackImportsTable is the table of recorded, not yet applied stacks.
const stackImportsTable = "plugin_kubernetes_stack_imports"

// Bounds of one imported stack.
const (
	maxStackManifestBytes = 1 << 20
	maxStackObjects       = 200
	stackApplyTimeout     = 2 * time.Minute
	maxStackOriginLen     = 500
)

// Codes of the stack import routes.
const (
	codeStackImportInvalid  = "err.kubernetes.stack_import_invalid"
	codeStackImportExists   = "err.kubernetes.stack_import_exists"
	codeStackImportNotFound = "err.kubernetes.stack_import_not_found"
	codeStackImportFailed   = "err.kubernetes.stack_import_failed"
	codeStackApplyFailed    = "err.kubernetes.stack_apply_failed"
	msgStackApplied         = "msg.kubernetes.stack_applied"
	msgStackImportRemoved   = "msg.kubernetes.stack_import_removed"
)

// permStacksManage gates recording, applying and discarding an imported stack.
const permStacksManage = "kubernetes.stacks.manage"

// Errors an import is refused with.
var (
	errStackImportInvalid  = errors.New("imported stack is not valid")
	errStackImportExists   = errors.New("an imported stack of that name already waits for this cluster and namespace")
	errStackImportNotFound = errors.New("imported stack not found")
)

// reStackName is the importer's stack name grammar; a namespace is checked with reNamespace (dataroot_probe.go).
var reStackName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// StackImport is one recorded stack as the page lists it; Objects names what an apply would write.
type StackImport struct {
	ID            string   `json:"id"`
	EnvironmentID string   `json:"environmentId"`
	ClusterID     string   `json:"clusterId"`
	Namespace     string   `json:"namespace"`
	Name          string   `json:"name"`
	Origin        string   `json:"origin"`
	Objects       []string `json:"objects"`
	CreatedBy     string   `json:"createdBy"`
	CreatedAt     string   `json:"createdAt"`
}

// stackImportsSchema is migrations/0005_stack_imports.sql, applied again on Init because an
// install updated into this version may not have run the new migration.
const stackImportsSchema = `CREATE TABLE IF NOT EXISTS ` + stackImportsTable + ` (
    id             TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL DEFAULT '',
    cluster_id     TEXT NOT NULL,
    namespace      TEXT NOT NULL,
    name           TEXT NOT NULL,
    manifest       TEXT NOT NULL,
    origin         TEXT NOT NULL DEFAULT '',
    created_by     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    UNIQUE (cluster_id, namespace, name)
)`

// stackImportStore owns stackImportsTable.
type stackImportStore struct {
	db pluginDB
}

func (s *stackImportStore) ensureSchema(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, stackImportsSchema); err != nil {
		return fmt.Errorf("creating %s: %w", stackImportsTable, err)
	}
	return nil
}

// parseStackManifest decodes a multi-document manifest into objects, each with a kind, an
// apiVersion and a name, and holds every namespaced-looking object to the chosen namespace: an
// object naming another one is refused, one naming none is put in it when applied.
func parseStackManifest(raw, namespace string) ([]unstructured.Unstructured, error) {
	if len(raw) > maxStackManifestBytes {
		return nil, fmt.Errorf("%w: the manifest is larger than %d bytes", errStackImportInvalid, maxStackManifestBytes)
	}
	dec := utilyaml.NewYAMLOrJSONDecoder(strings.NewReader(raw), 4096)
	var out []unstructured.Unstructured
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("%w: unreadable document: %w", errStackImportInvalid, err)
		}
		if len(doc) == 0 {
			continue
		}
		obj := unstructured.Unstructured{Object: doc}
		if obj.GetKind() == "List" {
			return nil, fmt.Errorf("%w: a List object is not supported; give each object as its own document", errStackImportInvalid)
		}
		if obj.GetKind() == "" || obj.GetAPIVersion() == "" || obj.GetName() == "" {
			return nil, fmt.Errorf("%w: document %d has no kind, apiVersion or metadata.name", errStackImportInvalid, len(out)+1)
		}
		if ns := obj.GetNamespace(); ns != "" && ns != namespace {
			return nil, fmt.Errorf("%w: %s %s names namespace %s, not %s", errStackImportInvalid, obj.GetKind(), obj.GetName(), ns, namespace)
		}
		if len(out) == maxStackObjects {
			return nil, fmt.Errorf("%w: more than %d objects", errStackImportInvalid, maxStackObjects)
		}
		out = append(out, obj)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: the manifest holds no object", errStackImportInvalid)
	}
	return out, nil
}

// objectNames lists "Kind/name" for each object, for the page and the audit.
func objectNames(objs []unstructured.Unstructured) []string {
	out := make([]string, 0, len(objs))
	for _, o := range objs {
		out = append(out, o.GetKind()+"/"+o.GetName())
	}
	return out
}

func newStackImportID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating an import id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// create records a stack; the same name for the same cluster and namespace is refused, not replaced.
func (s *stackImportStore) create(ctx context.Context, in StackImport, manifest string) (StackImport, error) {
	if !reStackName.MatchString(in.Name) || !reNamespace.MatchString(in.Namespace) || strings.TrimSpace(in.ClusterID) == "" {
		return StackImport{}, fmt.Errorf("%w: name, namespace or cluster", errStackImportInvalid)
	}
	objs, err := parseStackManifest(manifest, in.Namespace)
	if err != nil {
		return StackImport{}, err
	}
	if in.ID, err = newStackImportID(); err != nil {
		return StackImport{}, err
	}
	if len(in.Origin) > maxStackOriginLen {
		in.Origin = in.Origin[:maxStackOriginLen]
	}
	in.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	n, err := s.db.Exec(ctx, `INSERT INTO `+stackImportsTable+` (id, environment_id, cluster_id, namespace, name, manifest, origin, created_by, created_at)
		SELECT ?, ?, ?, ?, ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM `+stackImportsTable+` WHERE cluster_id = ? AND namespace = ? AND name = ?)`,
		in.ID, in.EnvironmentID, in.ClusterID, in.Namespace, in.Name, manifest, in.Origin, in.CreatedBy, in.CreatedAt, in.ClusterID, in.Namespace, in.Name)
	if err != nil {
		return StackImport{}, fmt.Errorf("recording the imported stack: %w", err)
	}
	if n == 0 {
		return StackImport{}, errStackImportExists
	}
	in.Objects = objectNames(objs)
	return in, nil
}

// list returns the recorded stacks, of one cluster when clusterID is set, oldest first.
func (s *stackImportStore) list(ctx context.Context, clusterID string) ([]StackImport, error) {
	q := `SELECT id, environment_id, cluster_id, namespace, name, manifest, origin, created_by, created_at FROM ` + stackImportsTable
	args := []any{}
	if clusterID != "" {
		q += ` WHERE cluster_id = ?`
		args = append(args, clusterID)
	}
	rows, err := s.db.Query(ctx, q+` ORDER BY created_at, name LIMIT 1000`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing imported stacks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []StackImport{}
	for rows.Next() {
		var si StackImport
		var manifest string
		if err := rows.Scan(&si.ID, &si.EnvironmentID, &si.ClusterID, &si.Namespace, &si.Name, &manifest, &si.Origin, &si.CreatedBy, &si.CreatedAt); err != nil {
			return nil, fmt.Errorf("reading an imported stack: %w", err)
		}
		si.Objects = []string{}
		if objs, err := parseStackManifest(manifest, si.Namespace); err == nil {
			si.Objects = objectNames(objs)
		}
		out = append(out, si)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing imported stacks: %w", err)
	}
	return out, nil
}

// get returns one recorded stack with its manifest.
func (s *stackImportStore) get(ctx context.Context, id string) (StackImport, string, error) {
	rows, err := s.db.Query(ctx, `SELECT id, environment_id, cluster_id, namespace, name, manifest, origin, created_by, created_at FROM `+
		stackImportsTable+` WHERE id = ? LIMIT 1`, id)
	if err != nil {
		return StackImport{}, "", fmt.Errorf("reading the imported stack: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return StackImport{}, "", fmt.Errorf("reading the imported stack: %w", err)
		}
		return StackImport{}, "", errStackImportNotFound
	}
	var si StackImport
	var manifest string
	if err := rows.Scan(&si.ID, &si.EnvironmentID, &si.ClusterID, &si.Namespace, &si.Name, &manifest, &si.Origin, &si.CreatedBy, &si.CreatedAt); err != nil {
		return StackImport{}, "", fmt.Errorf("reading the imported stack: %w", err)
	}
	return si, manifest, nil
}

// remove deletes one recorded stack.
func (s *stackImportStore) remove(ctx context.Context, id string) error {
	n, err := s.db.Exec(ctx, `DELETE FROM `+stackImportsTable+` WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("removing the imported stack: %w", err)
	}
	if n == 0 {
		return errStackImportNotFound
	}
	return nil
}

// plannedObject is one object ready to apply: where it lives in the API and in which namespace.
type plannedObject struct {
	Resource  schema.GroupVersionResource
	Namespace string
	Object    *unstructured.Unstructured
}

// planStackApply maps each object to its resource through the cluster's own discovery, puts each
// namespaced object without a namespace into the stack's namespace, and leaves cluster-scoped
// objects alone. A kind the cluster does not serve stops the plan before anything is written.
func planStackApply(mapper meta.RESTMapper, namespace string, objs []unstructured.Unstructured) ([]plannedObject, error) {
	out := make([]plannedObject, 0, len(objs))
	for i := range objs {
		o := objs[i].DeepCopy()
		gvk := o.GroupVersionKind()
		mapping, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
		if err != nil {
			return nil, fmt.Errorf("%s %s: the cluster does not serve this kind: %w", gvk.Kind, o.GetName(), err)
		}
		p := plannedObject{Resource: mapping.Resource, Object: o}
		if mapping.Scope.Name() == meta.RESTScopeNameNamespace {
			o.SetNamespace(namespace)
			p.Namespace = namespace
		}
		out = append(out, p)
	}
	return out, nil
}

// stackApplier applies a recorded stack to a cluster; the plugin's applier talks to the cluster,
// a test's records what it was asked.
type stackApplier interface {
	ApplyStack(ctx context.Context, clusterID, namespace string, objs []unstructured.Unstructured) error
}

// clusterStackApplier server-side applies through the cluster's dynamic client and discovery.
type clusterStackApplier struct {
	pool *ClientPool
	dyn  *dynamicClients
}

// stackFieldManager is the field manager an applied imported stack is written under.
const stackFieldManager = "mcharbor-import"

// ApplyStack creates the namespace when it is missing, then server-side applies every object with
// conflicts forced, as `kubectl apply --server-side --force-conflicts` does: the stack was last
// written by the tool it was imported from, which owns its fields until this apply takes them.
func (a clusterStackApplier) ApplyStack(ctx context.Context, clusterID, namespace string, objs []unstructured.Unstructured) error {
	ctx, cancel := context.WithTimeout(ctx, stackApplyTimeout)
	defer cancel()
	c, resolved, err := a.dyn.client(ctx, clusterID)
	if err != nil {
		return err
	}
	cs, err := a.pool.Get(ctx, resolved)
	if err != nil {
		return err
	}
	groups, err := restmapper.GetAPIGroupResources(cs.Discovery())
	if err != nil {
		return fmt.Errorf("reading the cluster's API resources: %w", err)
	}
	plan, err := planStackApply(restmapper.NewDiscoveryRESTMapper(groups), namespace, objs)
	if err != nil {
		return err
	}
	return applyPlan(ctx, c.dyn, namespace, plan)
}

// applyPlan writes the namespace and then each planned object, stopping at the first failure.
func applyPlan(ctx context.Context, dyn dynamic.Interface, namespace string, plan []plannedObject) error {
	opts := metav1.ApplyOptions{FieldManager: stackFieldManager, Force: true}
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": namespace}}}
	if _, err := dyn.Resource(schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}).Apply(ctx, namespace, ns, opts); err != nil {
		return fmt.Errorf("ensuring namespace %s: %w", namespace, err)
	}
	for _, p := range plan {
		var ri dynamic.ResourceInterface = dyn.Resource(p.Resource)
		if p.Namespace != "" {
			ri = dyn.Resource(p.Resource).Namespace(p.Namespace)
		}
		if _, err := ri.Apply(ctx, p.Object.GetName(), p.Object, opts); err != nil {
			return fmt.Errorf("applying %s %s: %w", p.Object.GetKind(), p.Object.GetName(), err)
		}
	}
	return nil
}
