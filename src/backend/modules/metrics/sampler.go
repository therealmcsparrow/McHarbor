// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	metricsc "github.com/therealmcsparrow/mcharbor/core/contracts/metrics"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// samplerChunk bounds how many container ids one query binds, under SQLite's variable limit.
const samplerChunk = 200

// Sampler answers the metrics contract from the tier-1 container_metrics rows the collector writes.
type Sampler struct{ db *sql.DB }

// NewSampler returns a Sampler over db.
func NewSampler(db *sql.DB) *Sampler { return &Sampler{db: db} }

var _ metricsc.ContainerSampler = (*Sampler)(nil)

// RecentContainerSamples averages each container's rows taken at or after since. An empty envID
// matches any environment, since a container id is unique on its own.
func (s *Sampler) RecentContainerSamples(ctx context.Context, envID string, containerIDs []string, since time.Time) (map[string]metricsc.ContainerSample, error) {
	out := make(map[string]metricsc.ContainerSample, len(containerIDs))
	for start := 0; start < len(containerIDs); start += samplerChunk {
		end := min(start+samplerChunk, len(containerIDs))
		if err := s.readChunk(ctx, envID, containerIDs[start:end], since, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Sampler) readChunk(ctx context.Context, envID string, ids []string, since time.Time, out map[string]metricsc.ContainerSample) error {
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)+2)
	args = append(args, since.UTC().Format(dbTimeLayout))
	query := "SELECT container_id, AVG(cpu_percent), AVG(mem_used), MAX(mem_limit), COUNT(*) FROM container_metrics WHERE sampled_at >= ? AND container_id IN (" + marks + ")" // SQL identifier: marks is only repeated "?," markers, every value is bound
	for _, id := range ids {
		args = append(args, id)
	}
	if envID != "" {
		query += ` AND environment_id = ?`
		args = append(args, envID)
	}
	query += ` GROUP BY container_id LIMIT 1000`
	rows, err := s.db.QueryContext(ctx, query, args...) // SQL identifier: query is fixed text plus "?" markers, every value is bound
	if err != nil {
		return fmt.Errorf("reading recent container samples: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	for rows.Next() {
		var (
			id       string
			cpu, mem float64
			limit    sql.NullInt64
			n        int
		)
		if err := rows.Scan(&id, &cpu, &mem, &limit, &n); err != nil {
			return fmt.Errorf("scanning a container sample: %w", err)
		}
		out[id] = metricsc.ContainerSample{ContainerID: id, CPUPercent: cpu, MemUsed: int64(mem), MemLimit: limit.Int64, Samples: n}
	}
	return rows.Err()
}
