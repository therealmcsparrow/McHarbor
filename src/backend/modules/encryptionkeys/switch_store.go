// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// SwitchInterrupted is a stored job whose node stopped before it finished; it is never written,
// only read from a job that says it runs while its heartbeat is gone.
const SwitchInterrupted = "interrupted"

const (
	switchHeartbeat = 30 * time.Second
	// switchStale is four missed heartbeats, so one slow write never reads as a dead node.
	switchStale = 2 * time.Minute
	// switchShown is how long an old job stays on the status page; the audit log keeps the history.
	switchShown = 7 * 24 * time.Hour
	// switchWriteTimeout lets a finishing job store its outcome while the node shuts down.
	switchWriteTimeout = 5 * time.Second
)

// SaveSwitchJob stores the job as the only one kept, so the status page of any node, and of this one
// after a restart, can show it. The job carries no passphrase and its errors are redacted.
func (s *Store) SaveSwitchJob(ctx context.Context, job SwitchJob) error {
	detail, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("encoding the switch job: %w", err)
	}
	now := formatTime(time.Now())
	return db.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM encryption_switch_jobs`); err != nil {
			return fmt.Errorf("replacing the switch job: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO encryption_switch_jobs (id, detail, started_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			job.ID, string(detail), formatTime(job.StartedAt), now, now); err != nil {
			return fmt.Errorf("storing the switch job: %w", err)
		}
		return nil
	})
}

// TouchSwitchJob is the running job's heartbeat.
func (s *Store) TouchSwitchJob(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE encryption_switch_jobs SET updated_at = ? WHERE id = ?`, formatTime(time.Now()), id); err != nil {
		return fmt.Errorf("refreshing the switch job: %w", err)
	}
	return nil
}

// StoredSwitchJob returns the stored job as of now, or nil when there is none worth showing. A job that
// claims to run without a recent heartbeat reads as SwitchInterrupted.
func (s *Store) StoredSwitchJob(ctx context.Context, now time.Time) (*SwitchJob, error) {
	var detail, updated string
	err := s.db.QueryRowContext(ctx, `SELECT detail, updated_at FROM encryption_switch_jobs LIMIT 1`).Scan(&detail, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the switch job: %w", err)
	}
	var job SwitchJob
	if err := json.Unmarshal([]byte(detail), &job); err != nil {
		return nil, fmt.Errorf("decoding the switch job: %w", err)
	}
	if now.Sub(job.StartedAt) > switchShown {
		return nil, nil
	}
	if (job.Status == SwitchRunning || job.Status == SwitchCopying) && now.Sub(parseTime(updated)) > switchStale {
		job.Status = SwitchInterrupted
	}
	return &job, nil
}

// StoredJob is Job, or the stored job when this node ran none since it started.
func (s *Switcher) StoredJob(ctx context.Context) (*SwitchJob, error) {
	if s == nil {
		return nil, nil
	}
	if job := s.Job(); job != nil {
		return job, nil
	}
	if s.ring == nil {
		return nil, nil
	}
	return s.ring.store.StoredSwitchJob(ctx, time.Now())
}

// persist stores this node's job as it is now. A failure is logged only: the switch matters more
// than its progress display.
func (s *Switcher) persist(ctx context.Context) {
	job := s.Job()
	if job == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), switchWriteTimeout)
	defer cancel()
	if err := s.ring.store.SaveSwitchJob(ctx, *job); err != nil {
		s.logger().Warn("storing the switch job's progress failed", "job", job.ID, "error", err)
	}
}

// beat refreshes the stored job until ctx ends or the returned stop is called; stop waits for it.
func (s *Switcher) beat(ctx context.Context, id string) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	// goroutine lifecycle: ends when stop cancels ctx; stop waits on done.
	go func() {
		defer close(done)
		tick := time.NewTicker(switchHeartbeat)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if err := s.ring.store.TouchSwitchJob(ctx, id); err != nil && ctx.Err() == nil {
					s.logger().Warn("refreshing the switch job failed", "job", id, "error", err)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
