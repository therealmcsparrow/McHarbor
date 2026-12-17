// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import (
	"context"
	"log/slog"
	"time"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
)

// signInPruneRole is cluster.RoleSignInHistoryPruner, spelled here because this module does
// not import the cluster module.
const signInPruneRole = "signin-history-pruner"

// signInPruneInterval is daily: the retention is counted in days, so a finer sweep only adds
// writes without deleting anything sooner in a way anyone could notice.
const signInPruneInterval = 24 * time.Hour

// signInLeaderCheck is how often a node asks whether it holds the role, so a node that becomes
// leader sweeps within minutes rather than at the next daily tick.
const signInLeaderCheck = 5 * time.Minute

// runSignInRetention applies the sign-in history retention on the elected node until ctx is
// cancelled: once when the node gains the role, then daily while it keeps it.
func runSignInRetention(ctx context.Context, svc *Service, coord coordc.Leader, logger *slog.Logger) {
	retentionLoop(ctx, coord, signInLeaderCheck, signInPruneInterval, func(ctx context.Context) {
		deleted, err := svc.PruneSignInHistory(ctx)
		if err != nil {
			logger.Error("sign-in history pruner failed", "error", err)
			return
		}
		if deleted > 0 {
			logger.Info("sign-in history pruned", "deleted", deleted)
		}
	})
}

// retentionLoop checks leadership every check and calls sweep when leadership is gained and
// every interval after, while it is held. A nil coordinator means a single node that always leads.
func retentionLoop(ctx context.Context, coord coordc.Leader, check, interval time.Duration, sweep func(context.Context)) {
	var last time.Time
	wasLeader := false
	once := func() {
		leader := coord == nil || coord.LeaderOf(ctx, signInPruneRole)
		if leader && (!wasLeader || time.Since(last) >= interval) {
			sweep(ctx)
			last = time.Now()
		}
		wasLeader = leader
	}
	once()
	ticker := time.NewTicker(check)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			once()
		}
	}
}
