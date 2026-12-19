// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"fmt"
	"strings"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// LiveReferencesError refuses a delete because something that still exists resolves the secret.
// It matches ErrInUse, so a caller written before the live/missing split keeps mapping it to 409.
type LiveReferencesError struct {
	Live []ImpactResource
}

// Error names how many live references block the delete; the resources ride in Live.
func (e *LiveReferencesError) Error() string {
	return fmt.Sprintf("secret has %d live references", len(e.Live))
}

// Is lets errors.Is(err, ErrInUse) keep working for every older caller.
func (e *LiveReferencesError) Is(target error) bool { return target == ErrInUse }

// DeleteOutcome is what a checked delete did besides removing the secret: the reference rows it
// pruned because their resource is gone, and the live references a forced delete broke.
type DeleteOutcome struct {
	Pruned int
	Broken []ImpactResource
}

// DeleteChecked removes a secret under the live-reference rule. A credential link blocks it
// outright, as Delete does. A resolver reference whose resource still exists, or cannot be
// confirmed gone, blocks it unless force is set; the caller decides who may force (the
// handler requires secrets.manage_global). References to resources that are gone never block
// and are pruned in the delete's own transaction.
func (s *Service) DeleteChecked(ctx context.Context, reg *ApplierRegistry, id string, force bool) (*DeleteOutcome, error) {
	sec, err := s.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sec.System {
		return nil, ErrSystemImmutable
	}
	// Probing is a network round trip per resource, so it runs before the transaction opens.
	impact, err := s.Impact(ctx, reg, id)
	if err != nil {
		return nil, err
	}
	live := []ImpactResource{}
	missing := map[string]bool{}
	for _, res := range impact.Resources {
		if strings.HasPrefix(res.ResourceType, linkResourcePrefix) {
			continue
		}
		if res.Missing {
			missing[res.ResourceType+"\x1f"+res.ResourceID] = true
			for _, superseded := range res.SupersededIDs {
				missing[res.ResourceType+"\x1f"+superseded] = true
			}
			continue
		}
		live = append(live, res)
	}
	if len(live) > 0 && !force {
		return nil, &LiveReferencesError{Live: live}
	}

	if afterDeleteProbe != nil {
		afterDeleteProbe()
	}

	out := &DeleteOutcome{}
	err = coredb.RetryOnBusy(ctx, 5, func() error {
		pruned, broken, err := s.deleteCheckedOnce(ctx, id, missing, force)
		out.Pruned, out.Broken = pruned, broken
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// afterDeleteProbe is a test seam that runs between the probe and the delete transaction, where a
// reference written by a concurrent deploy lands.
var afterDeleteProbe func()

// deleteCheckedOnce is one attempt: the link check, the prune of gone resources, the read of what
// is left and the DELETE share one transaction. What is left after the prune is, by definition,
// what the delete breaks, so Broken comes from these rows rather than from the earlier probe; a
// reference written after the probe is unknown to it and so is treated as live.
func (s *Service) deleteCheckedOnce(ctx context.Context, id string, missing map[string]bool, force bool) (int, []ImpactResource, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("beginning delete transaction: %w", err)
	}
	defer coredb.RollbackTx(tx)

	linked, err := linkReferences(ctx, tx, id)
	if err != nil {
		return 0, nil, err
	}
	if len(linked) > 0 {
		return 0, nil, ErrLinkedInUse
	}
	if _, err := pruneOrphanedLinks(ctx, tx, id); err != nil {
		return 0, nil, err
	}

	pruned := 0
	// bounded by the resources one secret is referenced from
	for key := range missing {
		resourceType, resourceID, _ := strings.Cut(key, "\x1f")
		result, err := tx.ExecContext(ctx,
			"DELETE FROM secret_references WHERE secret_id = ? AND resource_type = ? AND resource_id = ?",
			id, resourceType, resourceID)
		if err != nil {
			return 0, nil, fmt.Errorf("pruning a missing secret reference: %w", err)
		}
		pruned += int(coredb.RowsAffected(result))
	}

	remaining, err := referencesOf(ctx, tx, id)
	if err != nil {
		return 0, nil, err
	}
	broken := groupReferences(remaining)
	if len(broken) > 0 && !force {
		return 0, nil, &LiveReferencesError{Live: broken}
	}

	result, err := tx.ExecContext(ctx, "DELETE FROM secrets WHERE id = ?", id)
	if err != nil {
		return 0, nil, fmt.Errorf("deleting secret: %w", err)
	}
	if coredb.RowsAffected(result) == 0 {
		return 0, nil, ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, fmt.Errorf("committing secret delete: %w", err)
	}
	return pruned, broken, nil
}

// groupReferences folds reference rows into one entry per resource (fields merged, oldest applied
// version kept), skipping credential links, which the link check has already settled.
func groupReferences(refs []SecretReference) []ImpactResource {
	out := []ImpactResource{}
	index := map[string]int{}
	for _, ref := range refs {
		if strings.HasPrefix(ref.ResourceType, linkResourcePrefix) {
			continue
		}
		key := ref.ResourceType + "\x1f" + ref.ResourceID
		i, seen := index[key]
		if !seen {
			name := ref.ResourceID
			if ref.ResourceName != nil && *ref.ResourceName != "" {
				name = *ref.ResourceName
			}
			out = append(out, ImpactResource{ResourceType: ref.ResourceType, ResourceID: ref.ResourceID,
				ResourceName: name, EnvironmentID: ref.EnvironmentID, Fields: []string{}, AppliedVersion: ref.AppliedVersion})
			i = len(out) - 1
			index[key] = i
		}
		if ref.Field != nil && *ref.Field != "" {
			out[i].Fields = append(out[i].Fields, *ref.Field)
		}
		if ref.AppliedVersion < out[i].AppliedVersion {
			out[i].AppliedVersion = ref.AppliedVersion
		}
	}
	return out
}
