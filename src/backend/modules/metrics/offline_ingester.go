// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"context"
	"database/sql"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
)

// OfflineIngester writes the container samples an agent buffered while offline, for
// the agent module's replay path, which never imports this one.
type OfflineIngester struct{ db *sql.DB }

// NewOfflineIngester returns the ingester over db.
func NewOfflineIngester(db *sql.DB) OfflineIngester { return OfflineIngester{db: db} }

// IngestSamples stores one tick of buffered samples as container metrics.
func (b OfflineIngester) IngestSamples(ctx context.Context, envID string, sampledAt time.Time, samples []coreagent.OfflineMetricEntry) error {
	stats := make([]ContainerMetric, 0, len(samples))
	for _, m := range samples {
		stats = append(stats, ContainerMetric{
			ID:         m.ContainerID,
			Name:       m.ContainerName,
			Key:        m.ContainerKey,
			CPUPercent: m.CPUPercent,
			MemUsage:   m.MemUsed,
			MemLimit:   m.MemLimit,
			NetRx:      m.NetRx,
			NetTx:      m.NetTx,
			BlockRead:  m.BlockRead,
			BlockWrite: m.BlockWrite,
			PIDs:       uint64(m.PIDs),
		})
	}
	return IngestSamples(ctx, b.db, envID, sampledAt, stats)
}
