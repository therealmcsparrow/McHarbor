// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"net/http"
)

// Sweep deletes the old copies whose grace ended and resumes the items a restart left after the
// health window (healthy, backing_up, deleting), on the environments this node drives. One item
// failing does not stop the others; the next sweep tries it again.
func (e *Engine) Sweep(ctx context.Context) error { return e.sweepEnv(ctx, "") }

// sweepEnv is Sweep limited to envID, or every environment when envID is empty.
func (e *Engine) sweepEnv(ctx context.Context, envID string) error {
	due, err := e.svc.moves.DueDeletes(ctx, e.now())
	if err != nil {
		return err
	}
	open, err := e.svc.moves.OpenItems(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	drives := map[string]bool{}
	for _, it := range append(due, open...) {
		if seen[it.ID] || ctx.Err() != nil {
			continue
		}
		seen[it.ID] = true
		if envID != "" && it.EnvironmentID != envID {
			continue
		}
		switch it.Phase {
		case ItemGrace, ItemHealthy, ItemBackingUp, ItemDeleting:
		default:
			continue
		}
		d, ok := drives[it.EnvironmentID]
		if !ok {
			d = e.svc.drives(ctx, it.EnvironmentID)
			drives[it.EnvironmentID] = d
		}
		if !d {
			continue
		}
		if err := e.sweepItem(ctx, it); err != nil && !errors.Is(err, ErrPhaseConflict) && !errors.Is(err, errItemBusy) {
			e.svc.logger.Warn("dataroot: old copy not deleted yet", "item", it.ID, "error", err)
		}
	}
	return nil
}

func (e *Engine) sweepItem(ctx context.Context, it MoveItem) error {
	if it.Phase == ItemHealthy {
		m, err := e.svc.moves.Move(ctx, it.MoveID)
		if err != nil {
			return err
		}
		if err := e.enterGrace(ctx, m, it); err != nil {
			return err
		}
		return e.settle(ctx, m.ID)
	}
	_, err := e.deleteOldCopy(ctx, it, gateSweep, Actor{})
	return err
}

// itemOf loads an item and checks it belongs to moveID on envID, so a path naming another
// environment's move answers 404 rather than acting on it.
func (s *Service) itemOf(ctx context.Context, envID, moveID, itemID string) (Move, MoveItem, error) {
	m, err := s.moves.Move(ctx, moveID)
	if errors.Is(err, ErrMoveNotFound) || (err == nil && m.EnvironmentID != envID) {
		return Move{}, MoveItem{}, refuse(http.StatusNotFound, ErrDataRootMoveNotFound, nil)
	}
	if err != nil {
		return Move{}, MoveItem{}, err
	}
	it, err := s.moves.Item(ctx, itemID)
	if errors.Is(err, ErrMoveItemNotFound) || (err == nil && it.MoveID != moveID) {
		return Move{}, MoveItem{}, refuse(http.StatusNotFound, ErrDataRootMoveItemNotFound, nil)
	}
	if err != nil {
		return Move{}, MoveItem{}, err
	}
	return m, it, nil
}

// KeepItem cancels the scheduled delete of an old copy (G7); it stays on disk and in the Storage
// cleanup list until someone deletes it.
func (s *Service) KeepItem(ctx context.Context, envID, moveID, itemID string) (MoveItem, error) {
	if s.demo() {
		return MoveItem{}, refuse(http.StatusConflict, ErrDataRootDemoMode, nil)
	}
	_, it, err := s.itemOf(ctx, envID, moveID, itemID)
	if err != nil {
		return MoveItem{}, err
	}
	if it.Phase != ItemGrace && it.Phase != ItemHealthy {
		return MoveItem{}, refuse(http.StatusConflict, ErrDataRootItemNotKeepable, nil)
	}
	it, err = s.engine.finish(ctx, it, ItemKept, ItemReasonKeptByOperator, nil)
	if errors.Is(err, ErrPhaseConflict) {
		return MoveItem{}, refuse(http.StatusConflict, ErrDataRootItemNotKeepable, nil)
	}
	if err != nil {
		return MoveItem{}, err
	}
	return it, s.engine.settle(ctx, moveID)
}

// DeleteItemNow starts deleting an old copy in grace or kept, or one a failed item still holds,
// skipping the rest of the grace, and returns at once with the item as it is: gates G1 and G3-G6
// run again in the background, under the same audit, and a gate that fails keeps the copy with
// its reason. The item's phase (backing_up, deleting, done or kept) shows how far it got.
func (s *Service) DeleteItemNow(ctx context.Context, envID, moveID, itemID string, actor Actor) (MoveItem, error) {
	if s.demo() {
		return MoveItem{}, refuse(http.StatusConflict, ErrDataRootDemoMode, nil)
	}
	m, it, err := s.itemOf(ctx, envID, moveID, itemID)
	if err != nil {
		return MoveItem{}, err
	}
	if it.Phase != ItemGrace && it.Phase != ItemKept && (it.Phase != ItemFailed || !it.HoldsOldCopy()) {
		return MoveItem{}, refuse(http.StatusConflict, ErrDataRootItemNotDeletable, nil)
	}
	// The gates run as the move's requester, so a delete-now for a requester who is gone would
	// act in their name; it is refused until an admin restores the account.
	if err := s.requesterActive(ctx, m); errors.Is(err, errRequesterInactive) {
		return MoveItem{}, refuse(http.StatusConflict, ErrDataRootRequesterInactive, err)
	} else if err != nil {
		return MoveItem{}, err
	}
	e := s.engine
	if !e.claim(it.ID) {
		return MoveItem{}, refuse(http.StatusConflict, ErrDataRootItemNotDeletable, errItemBusy)
	}
	started := e.spawn(func(ctx context.Context) {
		defer e.release(it.ID)
		out, err := e.deleteClaimed(ctx, it, gateOperator, actor)
		if err != nil && !errors.Is(err, ErrPhaseConflict) {
			s.logger.Warn("dataroot: deleting an old copy now failed; it stays listed", "item", it.ID, "error", err)
			return
		}
		if out.Phase == ItemKept {
			s.logger.Info("dataroot: a delete gate kept the old copy", "item", it.ID, "reason", out.ErrorCode)
		}
	})
	if !started {
		e.release(it.ID)
		return MoveItem{}, refuse(http.StatusServiceUnavailable, ErrDataRootDeleteFailed, errEngineStopped)
	}
	return it, nil
}

// errEngineStopped reports a delete asked for while McHarbor shuts down.
var errEngineStopped = errors.New("the move engine is stopping")
