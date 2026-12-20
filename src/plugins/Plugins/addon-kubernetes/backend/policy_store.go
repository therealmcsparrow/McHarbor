// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rs/xid"
)

// policyStore owns `plugin_kubernetes_policy_assignments`: at most one PSS and one
// network-policy assignment per cluster and namespace. Spec is what McHarbor applied and
// is the reference drift is measured against; previous is what a PSS revert restores.
type policyStore struct {
	db pluginDB
}

// The two assignment kinds.
const (
	policyKindPSS    = "pss"
	policyKindNetpol = "netpol"
)

// Assignment states. A record is written as applying before the cluster is touched, so a
// crash or a failure part way through always leaves something revert can work from.
const (
	policyStateApplying = "applying"
	policyStateApplied  = "applied"
	policyStateFailed   = "failed"
)

// maxPolicyAssignments bounds one cluster's read; the check itself is bounded at 200 namespaces.
const maxPolicyAssignments = 1000

// PolicyAssignment is one stored assignment.
type PolicyAssignment struct {
	ID        string `json:"id"`
	ClusterID string `json:"clusterId"`
	Namespace string `json:"namespace"`
	Kind      string `json:"kind"`
	Pack      string `json:"pack"`
	State     string `json:"state"`
	// Labels is a PSS assignment's label set; Templates a network assignment's packs.
	Labels    map[string]string `json:"labels,omitempty"`
	Templates []netpolTemplate  `json:"templates,omitempty"`
	Previous  map[string]string `json:"previous,omitempty"`
	// Attempt is a re-apply in flight or failed over a last good record: Labels and Templates
	// keep what last succeeded, and Attempt holds what was being written.
	Attempt   *policyAttempt `json:"attempt,omitempty"`
	AppliedBy string         `json:"appliedBy"`
	AppliedAt string         `json:"appliedAt"`
	UpdatedAt string         `json:"updatedAt"`
}

// policyAttempt is the pack a re-apply was writing when it failed or was interrupted.
type policyAttempt struct {
	Pack      string            `json:"pack"`
	Labels    map[string]string `json:"labels,omitempty"`
	Templates []netpolTemplate  `json:"templates,omitempty"`
}

// policySpec is the JSON in the spec column.
type policySpec struct {
	Labels    map[string]string `json:"labels,omitempty"`
	Templates []netpolTemplate  `json:"templates,omitempty"`
	Attempt   *policyAttempt    `json:"attempt,omitempty"`
}

func (s *policyStore) ensureSchema(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `CREATE TABLE IF NOT EXISTS plugin_kubernetes_policy_assignments (
		id         TEXT PRIMARY KEY,
		cluster_id TEXT NOT NULL,
		namespace  TEXT NOT NULL,
		kind       TEXT NOT NULL,
		pack       TEXT NOT NULL,
		state      TEXT NOT NULL DEFAULT 'applied',
		spec       TEXT NOT NULL DEFAULT '{}',
		previous   TEXT NOT NULL DEFAULT '{}',
		applied_by TEXT NOT NULL DEFAULT '',
		applied_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE (cluster_id, namespace, kind)
	)`); err != nil {
		return fmt.Errorf("kubernetes: ensure policy schema: %w", err)
	}
	return nil
}

// purgeOrphans drops the assignments of a cluster that no longer exists.
func (s *policyStore) purgeOrphans(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_kubernetes_policy_assignments
		WHERE cluster_id NOT IN (SELECT id FROM plugin_kubernetes_clusters)`); err != nil {
		return fmt.Errorf("purging orphaned policy assignments: %w", err)
	}
	return nil
}

// list returns a cluster's assignments, ordered by namespace and kind.
func (s *policyStore) list(ctx context.Context, clusterID string) ([]PolicyAssignment, error) {
	rows, err := s.db.Query(ctx, `SELECT id, cluster_id, namespace, kind, pack, state, spec, previous, applied_by, applied_at, updated_at
		FROM plugin_kubernetes_policy_assignments WHERE cluster_id = ? ORDER BY namespace, kind LIMIT 1000`, clusterID)
	if err != nil {
		return nil, fmt.Errorf("listing policy assignments: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []PolicyAssignment{}
	for rows.Next() {
		var a PolicyAssignment
		var spec, previous string
		if err := rows.Scan(&a.ID, &a.ClusterID, &a.Namespace, &a.Kind, &a.Pack, &a.State, &spec, &previous, &a.AppliedBy, &a.AppliedAt, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning policy assignment: %w", err)
		}
		if err := decodeAssignment(&a, spec, previous); err != nil {
			return nil, err
		}
		out = append(out, a)
		if len(out) >= maxPolicyAssignments {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing policy assignments: %w", err)
	}
	return out, nil
}

func decodeAssignment(a *PolicyAssignment, spec, previous string) error {
	var sp policySpec
	if err := json.Unmarshal([]byte(spec), &sp); err != nil {
		return fmt.Errorf("decoding policy spec %s: %w", a.ID, err)
	}
	a.Labels, a.Templates, a.Attempt = sp.Labels, sp.Templates, sp.Attempt
	if err := json.Unmarshal([]byte(previous), &a.Previous); err != nil {
		return fmt.Errorf("decoding policy previous %s: %w", a.ID, err)
	}
	return nil
}

// get returns one assignment, or found false.
func (s *policyStore) get(ctx context.Context, clusterID, namespace, kind string) (PolicyAssignment, bool, error) {
	list, err := s.list(ctx, clusterID)
	if err != nil {
		return PolicyAssignment{}, false, err
	}
	for _, a := range list {
		if a.Namespace == namespace && a.Kind == kind {
			return a, true, nil
		}
	}
	return PolicyAssignment{}, false, nil
}

// put inserts or replaces the assignment for its cluster, namespace and kind. The applied
// time and the previous labels of an existing row are kept: previous is what the namespace
// looked like before McHarbor first touched it, not before the latest change.
func (s *policyStore) put(ctx context.Context, a PolicyAssignment) error {
	spec, err := json.Marshal(policySpec{Labels: a.Labels, Templates: a.Templates, Attempt: a.Attempt})
	if err != nil {
		return fmt.Errorf("encoding policy spec: %w", err)
	}
	previous, err := json.Marshal(nonNilMap(a.Previous))
	if err != nil {
		return fmt.Errorf("encoding policy previous: %w", err)
	}
	state := a.State
	if state == "" {
		state = policyStateApplied
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(ctx, `INSERT INTO plugin_kubernetes_policy_assignments
		(id, cluster_id, namespace, kind, pack, state, spec, previous, applied_by, applied_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(cluster_id, namespace, kind) DO UPDATE SET pack = excluded.pack, state = excluded.state,
			spec = excluded.spec, applied_by = excluded.applied_by, updated_at = excluded.updated_at`,
		xid.New().String(), a.ClusterID, a.Namespace, a.Kind, a.Pack, state, string(spec), string(previous), a.AppliedBy, now, now); err != nil {
		return fmt.Errorf("saving policy assignment: %w", err)
	}
	return nil
}

// setState moves one assignment to state.
func (s *policyStore) setState(ctx context.Context, clusterID, namespace, kind, state string) error {
	if _, err := s.db.Exec(ctx, `UPDATE plugin_kubernetes_policy_assignments SET state = ?, updated_at = ?
		WHERE cluster_id = ? AND namespace = ? AND kind = ?`,
		state, time.Now().UTC().Format(time.RFC3339), clusterID, namespace, kind); err != nil {
		return fmt.Errorf("setting policy assignment state: %w", err)
	}
	return nil
}

// remove deletes one assignment; removing none is not an error.
func (s *policyStore) remove(ctx context.Context, clusterID, namespace, kind string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_kubernetes_policy_assignments
		WHERE cluster_id = ? AND namespace = ? AND kind = ?`, clusterID, namespace, kind); err != nil {
		return fmt.Errorf("removing policy assignment: %w", err)
	}
	return nil
}

func nonNilMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// complete marks an assignment applied with its final content, in one statement, and clears
// any attempt it carried: the new pack is now the last good record.
func (s *policyStore) complete(ctx context.Context, a PolicyAssignment) error {
	spec, err := json.Marshal(policySpec{Labels: a.Labels, Templates: a.Templates})
	if err != nil {
		return fmt.Errorf("encoding policy spec: %w", err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE plugin_kubernetes_policy_assignments SET state = ?, pack = ?, spec = ?, applied_by = ?, updated_at = ?
		WHERE cluster_id = ? AND namespace = ? AND kind = ?`,
		policyStateApplied, a.Pack, string(spec), a.AppliedBy, time.Now().UTC().Format(time.RFC3339), a.ClusterID, a.Namespace, a.Kind); err != nil {
		return fmt.Errorf("completing policy assignment: %w", err)
	}
	return nil
}
