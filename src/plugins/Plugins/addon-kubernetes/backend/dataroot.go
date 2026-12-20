// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
)

// A cluster is a record this plugin owns, not a host environment, and the host's data-root
// module only accepts an environment reached through an agent or a local socket. The root
// a cluster's templates store their data under is therefore kept here, with the node it
// was validated on: a hostPath volume exists on one node, so the node is part of the root.

// permDataRootManage is the key that sets or clears a cluster's data root. It is global: the
// path decides where every later template workload on that cluster writes on a node's disk.
const permDataRootManage = "kubernetes.data_root.manage"

// maxDataRootLen bounds a stored root; a Linux path is at most 4096 bytes, and a folder this
// long is a mistake.
const maxDataRootLen = 1024

var (
	// errDataRootInvalid wraps every reason a root is refused before a cluster is asked.
	errDataRootInvalid = errors.New("data root refused")
	// errDataRootNotSet means the cluster has no root, which is a valid answer.
	errDataRootNotSet = errors.New("no data root is set for this cluster")
)

// reDataRootPath is the alphabet of a root. Spaces, quotes and shell characters are left out
// on purpose: the path ends up in a hostPath of a PersistentVolume and in audit rows.
var reDataRootPath = regexp.MustCompile(`^/[A-Za-z0-9._@+/-]*$`)

// deniedRoots (besides / itself) are the places a root may neither be, sit inside, nor contain: the system
// directories and the folders the kubelet and the container runtime own on a node. A root
// that contains one (such as /var, which holds /var/lib/kubelet) is refused too.
var deniedRoots = []string{
	"/etc", "/proc", "/sys", "/dev", "/boot", "/bin", "/sbin", "/lib", "/lib64", "/usr", "/run",
	"/etc/kubernetes", "/var/lib/kubelet", "/var/lib/containerd", "/var/lib/docker",
	"/var/lib/etcd", "/var/lib/rancher", "/var/lib/cni", "/var/run",
}

// underPath reports whether p is dir or lies below it; /srv/data2 is not under /srv/data.
func underPath(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}

// cleanDataRoot returns root cleaned, or the reason it cannot be a data root.
func cleanDataRoot(root string) (string, error) {
	root = strings.TrimSpace(root)
	switch {
	case root == "":
		return "", fmt.Errorf("%w: the path is empty", errDataRootInvalid)
	case len(root) > maxDataRootLen:
		return "", fmt.Errorf("%w: the path is longer than %d bytes", errDataRootInvalid, maxDataRootLen)
	case !strings.HasPrefix(root, "/"):
		return "", fmt.Errorf("%w: the path must be absolute", errDataRootInvalid)
	case !reDataRootPath.MatchString(root):
		return "", fmt.Errorf("%w: the path may only hold letters, digits and . _ @ + - /", errDataRootInvalid)
	}
	for _, part := range strings.Split(root, "/") {
		if part == ".." || part == "." {
			return "", fmt.Errorf("%w: the path may not hold . or .. segments", errDataRootInvalid)
		}
	}
	clean := path.Clean(root)
	if clean == "/" {
		return "", fmt.Errorf("%w: the filesystem root cannot be a data root", errDataRootInvalid)
	}
	for _, denied := range deniedRoots {
		if underPath(clean, denied) || underPath(denied, clean) {
			return "", fmt.Errorf("%w: %s is, holds or lies inside the system folder %s", errDataRootInvalid, clean, denied)
		}
	}
	return clean, nil
}

// RootBinding is a cluster's validated data root: the folder, and the node it was checked on.
// Hostname is the value of the node's kubernetes.io/hostname label, which is what a PersistentVolume's
// node affinity selects on and which may differ from the node's name.
type RootBinding struct {
	ClusterID   string `json:"clusterId"`
	Root        string `json:"root"`
	Node        string `json:"node"`
	Hostname    string `json:"hostname"`
	ValidatedAt string `json:"validatedAt"`
	ValidatedBy string `json:"validatedBy"`
}

// dataRootStore owns `plugin_kubernetes_data_roots`: at most one root per cluster.
type dataRootStore struct {
	db pluginDB
}

// ensureSchema creates the table where an install upgraded into this build lacks it.
func (s *dataRootStore) ensureSchema(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `CREATE TABLE IF NOT EXISTS plugin_kubernetes_data_roots (
		cluster_id   TEXT PRIMARY KEY,
		root         TEXT NOT NULL,
		node         TEXT NOT NULL,
		hostname     TEXT NOT NULL,
		validated_at TEXT NOT NULL,
		validated_by TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		return fmt.Errorf("kubernetes: ensure data root schema: %w", err)
	}
	return nil
}

// purgeOrphans drops the root of a cluster that no longer exists.
func (s *dataRootStore) purgeOrphans(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_kubernetes_data_roots
		WHERE cluster_id NOT IN (SELECT id FROM plugin_kubernetes_clusters)`); err != nil {
		return fmt.Errorf("purging orphaned data roots: %w", err)
	}
	return nil
}

// get returns the cluster's root, or errDataRootNotSet.
func (s *dataRootStore) get(ctx context.Context, clusterID string) (RootBinding, error) {
	rows, err := s.db.Query(ctx, `SELECT cluster_id, root, node, hostname, validated_at, validated_by
		FROM plugin_kubernetes_data_roots WHERE cluster_id = ? LIMIT 1`, clusterID)
	if err != nil {
		return RootBinding{}, fmt.Errorf("reading data root: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var b RootBinding
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return RootBinding{}, fmt.Errorf("reading data root: %w", err)
		}
		return RootBinding{}, errDataRootNotSet
	}
	if err := rows.Scan(&b.ClusterID, &b.Root, &b.Node, &b.Hostname, &b.ValidatedAt, &b.ValidatedBy); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RootBinding{}, errDataRootNotSet
		}
		return RootBinding{}, fmt.Errorf("scanning data root: %w", err)
	}
	return b, nil
}

// put stores or replaces the cluster's root.
func (s *dataRootStore) put(ctx context.Context, b RootBinding) error {
	if b.ValidatedAt == "" {
		b.ValidatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO plugin_kubernetes_data_roots
		(cluster_id, root, node, hostname, validated_at, validated_by) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(cluster_id) DO UPDATE SET root = excluded.root, node = excluded.node,
			hostname = excluded.hostname, validated_at = excluded.validated_at, validated_by = excluded.validated_by`,
		b.ClusterID, b.Root, b.Node, b.Hostname, b.ValidatedAt, b.ValidatedBy); err != nil {
		return fmt.Errorf("saving data root: %w", err)
	}
	return nil
}

// remove clears the cluster's root; clearing none is not an error.
func (s *dataRootStore) remove(ctx context.Context, clusterID string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_kubernetes_data_roots WHERE cluster_id = ?`, clusterID); err != nil {
		return fmt.Errorf("clearing data root: %w", err)
	}
	return nil
}
