// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
)

// CommitResult is a commit step's answer: what it removed and what it could not, per item.
type CommitResult struct {
	Removed int           `json:"removed"`
	Failed  []CommitIssue `json:"failed"`
}

// CommitIssue is one item whose old containers or volumes are still on the old host.
type CommitIssue struct {
	ItemID string `json:"itemId"`
	Ref    string `json:"ref"`
	Error  string `json:"error"`
}

// committable reports whether the run is over and moved at least one item.
func committable(m *Migration) bool {
	if m.Status != StatusDone && m.Status != StatusFailed {
		return false
	}
	for _, it := range m.Items {
		if it.Status == ItemDone && it.Kind != KindSecret {
			return true
		}
	}
	return false
}

// sourceContainers returns, per moved item, the ids of its containers still on the old host and
// whether any of them runs.
func sourceContainers(m *Migration, inv HostInventory) (map[string][]string, []string) {
	byItem := map[string][]string{}
	var running []string
	for _, it := range m.Items {
		if it.Status != ItemDone || it.Kind == KindSecret {
			continue
		}
		for _, c := range inv.Containers {
			if (it.Kind == KindStack && c.Project == it.Ref) || (it.Kind == KindContainer && c.ID == it.Ref) {
				byItem[it.ID] = append(byItem[it.ID], c.ID)
				if c.Running {
					running = append(running, c.Name)
				}
			}
		}
	}
	return byItem, running
}

// CommitContainers removes the stopped containers of everything that moved from the old host (compose
// down without volumes). It is refused while any of them runs, checks afterwards that each one is gone,
// and is recorded as done only when every one is; an item whose containers remain carries the reason.
func (s *Service) CommitContainers(ctx context.Context, user Actor, id string, confirm bool) (CommitResult, error) {
	if !confirm {
		return CommitResult{}, ErrConfirm
	}
	if _, err := s.Get(ctx, user, id); err != nil {
		return CommitResult{}, err
	}
	touched := false
	ctx, unlock, err := s.acquireOp(ctx, id, &touched)
	if err != nil {
		return CommitResult{}, err
	}
	defer unlock()
	m, err := s.d.Store.get(ctx, id)
	if err != nil {
		return CommitResult{}, err
	}
	if !committable(m) || m.CommittedContainers != "" {
		return CommitResult{}, ErrWrongState
	}
	if err := s.requireItems(ctx, user.ID, m); err != nil {
		return CommitResult{}, err
	}
	before, err := s.d.Hosts.Inventory(ctx, m.SourceEnv)
	if err != nil {
		return CommitResult{}, err
	}
	byItem, running := sourceContainers(m, before)
	if len(running) > 0 {
		err := fmt.Errorf("%w: %s", ErrSourceRunning, strings.Join(running, ", "))
		s.auditRun(ctx, user, m, "envmigrate.committed_containers", m.Plan.SourceName, "refused: "+err.Error())
		return CommitResult{}, err
	}
	removeErrs := map[string][]string{}
	for itemID, ids := range byItem {
		for _, cid := range ids {
			if err := s.stillHeld(ctx); err != nil {
				s.auditRun(ctx, user, m, "envmigrate.committed_containers", m.Plan.SourceName, "stopped: operation lock lost")
				return CommitResult{}, err
			}
			if err := s.d.Hosts.RemoveContainer(ctx, m.SourceEnv, cid); err != nil {
				removeErrs[itemID] = append(removeErrs[itemID], err.Error())
				continue
			}
			s.markRemoved(ctx, m, itemID, &touched)
		}
	}
	after, err := s.d.Hosts.Inventory(ctx, m.SourceEnv)
	if err != nil {
		return CommitResult{}, err
	}
	left, _ := sourceContainers(m, after)
	res := CommitResult{}
	for i := range m.Items {
		it := &m.Items[i]
		if it.Status != ItemDone || it.Kind == KindSecret {
			continue
		}
		removedHere := len(byItem[it.ID]) - len(left[it.ID])
		res.Removed += removedHere
		if removedHere > 0 {
			// Even one removed container means the old copy can no longer be started as it was.
			it.Verify.SourceRemoved = true
			touched = true
		}
		it.Verify.CommitError = ""
		if len(left[it.ID]) > 0 {
			reason := fmt.Sprintf("%d container(s) still on %s", len(left[it.ID]), m.Plan.SourceName)
			if len(removeErrs[it.ID]) > 0 {
				reason += ": " + strings.Join(removeErrs[it.ID], "; ")
			}
			it.Verify.CommitError = reason
			res.Failed = append(res.Failed, CommitIssue{ItemID: it.ID, Ref: it.Ref, Error: reason})
		}
		s.save(ctx, m, it)
	}
	details := fmt.Sprintf("removed=%d failed=%d", res.Removed, len(res.Failed))
	if len(res.Failed) > 0 {
		s.auditRun(ctx, user, m, "envmigrate.committed_containers", m.Plan.SourceName, "incomplete: "+details)
		return res, ErrCommitIncomplete
	}
	if err := s.markCommitted(ctx, id, "committed_containers"); err != nil {
		s.auditRun(ctx, user, m, "envmigrate.committed_containers", m.Plan.SourceName, "not recorded: "+details)
		return res, err
	}
	s.auditRun(ctx, user, m, "envmigrate.committed_containers", m.Plan.SourceName, details)
	return res, nil
}

// CommitVolumes removes the old host's volumes of everything that moved. It needs the old environment's
// name typed, runs only after the containers were committed, never removes a volume an item that did
// not move still uses, and is recorded as done only when every volume is gone.
func (s *Service) CommitVolumes(ctx context.Context, user Actor, id, confirmName string) (CommitResult, error) {
	if _, err := s.Get(ctx, user, id); err != nil {
		return CommitResult{}, err
	}
	touched := false
	ctx, unlock, err := s.acquireOp(ctx, id, &touched)
	if err != nil {
		return CommitResult{}, err
	}
	defer unlock()
	m, err := s.d.Store.get(ctx, id)
	if err != nil {
		return CommitResult{}, err
	}
	if strings.TrimSpace(confirmName) == "" || strings.TrimSpace(confirmName) != m.Plan.SourceName {
		return CommitResult{}, ErrConfirmName
	}
	if m.CommittedContainers == "" || m.CommittedVolumes != "" {
		return CommitResult{}, ErrWrongState
	}
	if err := s.requireItems(ctx, user.ID, m); err != nil {
		return CommitResult{}, err
	}
	keep := map[string]bool{}
	for _, it := range m.Items {
		if it.Status != ItemDone {
			for _, v := range volumesOf(m, it) {
				keep[v] = true
			}
		}
	}
	res := CommitResult{}
	removed := map[string]bool{}
	for i := range m.Items {
		it := &m.Items[i]
		if it.Status != ItemDone || it.Kind == KindSecret {
			continue
		}
		var problems []string
		for _, v := range volumesOf(m, *it) {
			if keep[v] {
				continue
			}
			if !removed[v] {
				if err := s.stillHeld(ctx); err != nil {
					s.auditRun(ctx, user, m, "envmigrate.committed_volumes", m.Plan.SourceName, "stopped: operation lock lost")
					return CommitResult{}, err
				}
				if err := s.d.Hosts.RemoveVolume(ctx, m.SourceEnv, v); err != nil {
					problems = append(problems, err.Error())
				} else {
					s.markRemoved(ctx, m, it.ID, &touched)
				}
			}
			exists, _, _, err := s.d.Hosts.VolumeState(ctx, m.SourceEnv, v)
			switch {
			case err != nil:
				problems = append(problems, fmt.Sprintf("volume %s could not be checked: %v", v, err))
			case exists:
				problems = append(problems, fmt.Sprintf("volume %s is still on %s", v, m.Plan.SourceName))
			case !removed[v]:
				removed[v] = true
				res.Removed++
			}
			if removed[v] {
				it.Verify.SourceRemoved = true
				touched = true
			}
		}
		it.Verify.CommitError = strings.Join(problems, "; ")
		if len(problems) > 0 {
			res.Failed = append(res.Failed, CommitIssue{ItemID: it.ID, Ref: it.Ref, Error: it.Verify.CommitError})
		}
		s.save(ctx, m, it)
	}
	details := fmt.Sprintf("removed=%d failed=%d", res.Removed, len(res.Failed))
	if len(res.Failed) > 0 {
		s.auditRun(ctx, user, m, "envmigrate.committed_volumes", m.Plan.SourceName, "incomplete: "+details)
		return res, ErrCommitIncomplete
	}
	if err := s.markCommitted(ctx, id, "committed_volumes"); err != nil {
		s.auditRun(ctx, user, m, "envmigrate.committed_volumes", m.Plan.SourceName, "not recorded: "+details)
		return res, err
	}
	s.auditRun(ctx, user, m, "envmigrate.committed_volumes", m.Plan.SourceName, details)
	return res, nil
}

// markCommitted stamps the commit column under the step's own lock token; a lost lock records nothing.
func (s *Service) markCommitted(ctx context.Context, id, column string) error {
	l := leaseFrom(ctx)
	if l == nil || l.lost.Load() {
		return ErrLockLost
	}
	if err := s.d.Store.markCommitted(ctx, id, l.token, column, s.stamp()); err != nil {
		if errors.Is(err, ErrLockLost) {
			l.lost.Store(true)
		}
		return err
	}
	return nil
}

// markRemoved records, the moment a removal succeeds and before anything else can fail, that the item's
// old copy is no longer whole and that the migration touched the old host.
func (s *Service) markRemoved(ctx context.Context, m *Migration, itemID string, touched *bool) {
	if !*touched {
		if err := s.d.Store.markTouched(ctx, m.ID); err != nil {
			s.d.Log.Error("envmigrate: recording a removal failed", "migration", m.ID, "error", err)
		}
	}
	*touched = true
	for i := range m.Items {
		if m.Items[i].ID == itemID && !m.Items[i].Verify.SourceRemoved {
			m.Items[i].Verify.SourceRemoved = true
			s.save(ctx, m, &m.Items[i])
		}
	}
}

// volumesOf returns the named volumes a stack or container item carried.
func volumesOf(m *Migration, it Item) []string {
	var out []string
	switch it.Kind {
	case KindStack:
		if st, ok := planStack(m, it.Ref); ok {
			for _, v := range st.Volumes {
				out = append(out, v.Name)
			}
		}
	case KindContainer:
		if c, ok := planContainer(m, it.Ref); ok {
			for _, v := range c.Volumes {
				out = append(out, v.Name)
			}
		}
	}
	return out
}

// RetireCheck says whether the old environment may be merged into the new one: the old containers
// were committed, no stack or container ended rolled back or failed (the merge would re-point it at
// the new host while it still runs on the old one), and nothing of a moved workload runs on the old host.
func (s *Service) RetireCheck(ctx context.Context, user Actor, id string) error {
	m, err := s.Get(ctx, user, id)
	if err != nil {
		return err
	}
	if m.CommittedContainers == "" {
		return fmt.Errorf("%w: remove the old containers first", ErrRetireBlocked)
	}
	var stuck []string
	for _, it := range m.Items {
		if it.Kind != KindSecret && (it.Status == ItemRolledBack || it.Status == ItemFailed) {
			stuck = append(stuck, it.Ref)
		}
	}
	if len(stuck) > 0 {
		return fmt.Errorf("%w: %s did not move (rolled back or failed)", ErrRetireBlocked, strings.Join(stuck, ", "))
	}
	inv, err := s.d.Hosts.Inventory(ctx, m.SourceEnv)
	if err != nil {
		return err
	}
	if _, running := sourceContainers(m, inv); len(running) > 0 {
		return fmt.Errorf("%w: %s", ErrSourceRunning, strings.Join(running, ", "))
	}
	return nil
}

// Backup takes an instance backup before the old environment is retired through the merge, and copies
// it to the instance-backup schedule's storage locations.
func (s *Service) Backup(ctx context.Context, user Actor, id, passphrase string) (ibc.UpgradeBackup, error) {
	m, err := s.Get(ctx, user, id)
	if err != nil {
		return ibc.UpgradeBackup{}, err
	}
	if s.d.Backup == nil {
		return ibc.UpgradeBackup{}, ErrBackupUnavailable
	}
	if err := s.require(ctx, user.ID, "", permInstanceBackupManage); err != nil {
		return ibc.UpgradeBackup{}, err
	}
	b, err := s.d.Backup.BackupBeforeUpgrade(ctx, user.ID, "Before retiring "+m.Plan.SourceName+" after environment migration "+m.ID, passphrase)
	if err != nil {
		return ibc.UpgradeBackup{}, err
	}
	return s.d.Backup.CopyUpgradeBackup(ctx, b), nil
}
