// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// The states a policy's stack is in. A stack is asleep from the moment its routes are parked until the
// wake has started it and given the routes back; waking covers the start itself.
const (
	StateAwake  = "awake"
	StateAsleep = "asleep"
	StateWaking = "waking"
)

// Policy is what an operator sets: sleep after IdleMinutes without requests, hold a request that wakes
// the stack for up to HoldSeconds, and let the proxy reach McHarbor's wake handler at WakeURL.
type Policy struct {
	StackName   string `json:"stackName"`
	Enabled     bool   `json:"enabled"`
	IdleMinutes int    `json:"idleMinutes"`
	HoldSeconds int    `json:"holdSeconds"`
	WakeURL     string `json:"wakeUrl"`
}

// Record is a stored policy with the state the loop keeps beside it. The token hash and the request
// counter never leave the module.
type Record struct {
	ID string `json:"id"`
	Policy
	EnvironmentID string `json:"environmentId"`
	State         string `json:"state"`
	LastRequestAt string `json:"lastRequestAt"`
	SleptAt       string `json:"sleptAt"`
	WokeAt        string `json:"wokeAt"`
	// LastError is the code of the last thing that went wrong, or the cause of a failed wake; empty when none.
	LastError string `json:"lastError"`
	UpdatedBy string `json:"updatedBy"`
	UpdatedAt string `json:"updatedAt"`

	tokenHash   string
	counter     float64
	counterSeen bool
}

// ErrNoPolicy is returned when a stack has no stored sleep policy.
var ErrNoPolicy = errors.New("stacksleep: no policy for that stack")

// store is the module's data layer.
type store struct{ db *sql.DB }

const recordColumns = `id, stack_name, environment_id, enabled, idle_minutes, hold_seconds, wake_url, state, token_hash,
request_counter, counter_seen, last_request_at, slept_at, woke_at, last_error, updated_by, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanRecord(row rowScanner) (Record, error) {
	var r Record
	var enabled, seen int
	err := row.Scan(&r.ID, &r.StackName, &r.EnvironmentID, &enabled, &r.IdleMinutes, &r.HoldSeconds, &r.WakeURL, &r.State, &r.tokenHash,
		&r.counter, &seen, &r.LastRequestAt, &r.SleptAt, &r.WokeAt, &r.LastError, &r.UpdatedBy, &r.UpdatedAt)
	r.Enabled, r.counterSeen = enabled == 1, seen == 1
	return r, err
}

func (s *store) query(ctx context.Context, where string, args ...any) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+recordColumns+` FROM stack_sleep_policies `+where+` LIMIT 1000`, args...) // SQL identifier: where is one of the fixed clauses below, every value is bound
	if err != nil {
		return nil, fmt.Errorf("reading sleep policies: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Record{}
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning a sleep policy: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *store) one(ctx context.Context, where string, args ...any) (Record, error) {
	recs, err := s.query(ctx, where, args...)
	if err != nil {
		return Record{}, err
	}
	if len(recs) == 0 {
		return Record{}, ErrNoPolicy
	}
	return recs[0], nil
}

// get returns one stack's policy, or ErrNoPolicy.
func (s *store) get(ctx context.Context, stack string) (Record, error) {
	return s.one(ctx, `WHERE stack_name = ?`, stack)
}

// byToken returns the policy whose stack was parked with the token of that hash, or ErrNoPolicy.
func (s *store) byToken(ctx context.Context, hash string) (Record, error) {
	if hash == "" {
		return Record{}, ErrNoPolicy
	}
	return s.one(ctx, `WHERE token_hash = ?`, hash)
}

// watched lists every policy the loop must look at: the enabled ones, and any that still has a stack
// asleep or routes parked, so turning a policy off never strands a sleeping stack.
func (s *store) watched(ctx context.Context) ([]Record, error) {
	return s.query(ctx, `WHERE enabled = 1 OR state != 'awake' OR token_hash != '' ORDER BY stack_name`)
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// upsert saves a policy. A new or re-enabled policy counts its idle time from now, so turning it on
// never puts a stack to sleep at once; the loop's own state is kept otherwise.
func (s *store) upsert(ctx context.Context, p Policy, envID, userID string, at time.Time, restartIdle bool) error {
	now := stamp(at)
	_, err := s.db.ExecContext(ctx, `INSERT INTO stack_sleep_policies (id, stack_name, environment_id, enabled, idle_minutes, hold_seconds,
		wake_url, last_request_at, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(stack_name) DO UPDATE SET environment_id = excluded.environment_id, enabled = excluded.enabled,
		  idle_minutes = excluded.idle_minutes, hold_seconds = excluded.hold_seconds, wake_url = excluded.wake_url,
		  last_request_at = CASE WHEN ? = 1 THEN excluded.last_request_at ELSE stack_sleep_policies.last_request_at END,
		  counter_seen = CASE WHEN ? = 1 THEN 0 ELSE stack_sleep_policies.counter_seen END,
		  last_error = CASE WHEN ? = 1 THEN '' ELSE stack_sleep_policies.last_error END,
		  updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		xid.New().String(), p.StackName, envID, b2i(p.Enabled), p.IdleMinutes, p.HoldSeconds, p.WakeURL, now, userID, now, now,
		b2i(restartIdle), b2i(restartIdle), b2i(restartIdle))
	if err != nil {
		return fmt.Errorf("saving the sleep policy: %w", err)
	}
	return nil
}

func (s *store) exec(ctx context.Context, what, q string, args ...any) error {
	if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// setCounter records the proxy's request counter and, when it moved, the time of the last request.
func (s *store) setCounter(ctx context.Context, id string, counter float64, lastRequestAt string) error {
	return s.exec(ctx, "recording the request counter",
		`UPDATE stack_sleep_policies SET request_counter = ?, counter_seen = 1, last_request_at = ? WHERE id = ?`, counter, lastRequestAt, id)
}

// setAsleep marks the stack asleep under a fresh token before its routes are parked, so a request that
// arrives while the containers are being stopped already finds a stack to wake.
func (s *store) setAsleep(ctx context.Context, id, tokenHash string, at time.Time) error {
	return s.exec(ctx, "recording the sleep",
		`UPDATE stack_sleep_policies SET state = 'asleep', token_hash = ?, slept_at = ?, last_error = '' WHERE id = ?`, tokenHash, stamp(at), id)
}

// setState records a state change alone.
func (s *store) setState(ctx context.Context, id, state string) error {
	return s.exec(ctx, "recording the sleep state", `UPDATE stack_sleep_policies SET state = ? WHERE id = ?`, state, id)
}

// setAwake marks a woken stack awake. Its idle time restarts and the request counter is read afresh,
// because the proxy may have restarted while it slept. The token stays until the routes are given back.
func (s *store) setAwake(ctx context.Context, id string, at time.Time) error {
	return s.exec(ctx, "recording the wake",
		`UPDATE stack_sleep_policies SET state = 'awake', woke_at = ?, last_request_at = ?, counter_seen = 0, last_error = '' WHERE id = ?`,
		stamp(at), stamp(at), id)
}

// clearToken forgets the token once no route sends it any more, which is what closes the wake handler
// to that stack.
func (s *store) clearToken(ctx context.Context, id string) error {
	return s.exec(ctx, "clearing the wake token", `UPDATE stack_sleep_policies SET token_hash = '' WHERE id = ?`, id)
}

// maxError bounds the text a policy keeps of a failure.
const maxError = 500

// setError records the last failure, or clears it with an empty string.
func (s *store) setError(ctx context.Context, id, msg string) error {
	if len(msg) > maxError {
		msg = msg[:maxError]
	}
	return s.exec(ctx, "recording the sleep error", `UPDATE stack_sleep_policies SET last_error = ? WHERE id = ?`, msg, id)
}

// remove deletes the policy of a stack that no longer exists.
func (s *store) remove(ctx context.Context, stack string) error {
	return s.exec(ctx, "deleting the sleep policy of a removed stack", `DELETE FROM stack_sleep_policies WHERE stack_name = ?`, stack)
}

// wakeScopes lists one (environment, operator) pair per environment that has a policy, so the guard can ask
// each environment's proxy who is on its wake network now. The operator is the one the plugin judges the
// call as.
func (s *store) wakeScopes(ctx context.Context) (map[string]string, error) {
	recs, err := s.query(ctx, `WHERE environment_id != '' AND updated_by != '' ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range recs {
		if _, ok := out[r.EnvironmentID]; !ok {
			out[r.EnvironmentID] = r.UpdatedBy
		}
	}
	return out, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
