// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Scan gates a policy can apply before it updates a container.
const (
	ScanGateOff           = "off"
	ScanGateNoNewCritical = "no_new_critical"
	ScanGateNoNewHigh     = "no_new_high"
)

// MaxImageAgeHours caps the release cooldown at thirty days; a longer wait is a
// policy that should be disabled rather than one that silently never applies.
const MaxImageAgeHours = 720

// containerUpdateCategory groups the runner's rows in the settings table: its
// master switch, and gate rows an earlier build wrote there before the columns.
const (
	containerUpdateCategory   = "container_updates"
	containerUpdateRunnerKey  = "container_update_runner_enabled"
	containerUpdateGatePrefix = "container_update_gates:"
)

// The health wait after an update. The upper bound keeps one container's update inside a
// run that other containers are queued behind; 0 in a stored or sent value means the default.
const (
	DefaultHealthTimeoutSeconds = 120
	DefaultSettleSeconds        = 30
	MinHealthTimeoutSeconds     = 10
	MaxHealthTimeoutSeconds     = 900
	MaxSettleSeconds            = 600
)

// ErrInvalidScanGate and ErrInvalidImageAge are the validation failures a policy
// write can carry; the handler maps both to err.invalid_body with this text as cause.
var (
	ErrInvalidScanGate      = errors.New("scanGate must be off, no_new_critical or no_new_high")
	ErrInvalidImageAge      = fmt.Errorf("minImageAgeHours must be between 0 and %d", MaxImageAgeHours)
	ErrInvalidHealthTimeout = fmt.Errorf("healthTimeoutSeconds must be between %d and %d", MinHealthTimeoutSeconds, MaxHealthTimeoutSeconds)
	ErrInvalidSettle        = fmt.Errorf("settleSeconds must be between 1 and %d and no longer than healthTimeoutSeconds", MaxSettleSeconds)
)

// PolicyGates are the safety checks a policy runs before, and after, it changes a container.
type PolicyGates struct {
	MinImageAgeHours int    `json:"minImageAgeHours"`
	ScanGate         string `json:"scanGate"`
	// RollbackOnUnhealthy keeps the old container until the new one is healthy.
	RollbackOnUnhealthy  bool `json:"rollbackOnUnhealthy"`
	HealthTimeoutSeconds int  `json:"healthTimeoutSeconds"`
	SettleSeconds        int  `json:"settleSeconds"`
}

// normalizeHealth fills the health-wait defaults and checks the pair together.
func normalizeHealth(timeout, settle int) (int, int, error) {
	if timeout == 0 {
		timeout = DefaultHealthTimeoutSeconds
	}
	if settle == 0 {
		settle = DefaultSettleSeconds
	}
	if timeout < MinHealthTimeoutSeconds || timeout > MaxHealthTimeoutSeconds {
		return timeout, settle, ErrInvalidHealthTimeout
	}
	if settle < 1 || settle > MaxSettleSeconds || settle > timeout {
		return timeout, settle, ErrInvalidSettle
	}
	return timeout, settle, nil
}

// normalizeGates fills the defaults and reports the first invalid field.
func normalizeGates(g PolicyGates) (PolicyGates, error) {
	var err error
	if g.HealthTimeoutSeconds, g.SettleSeconds, err = normalizeHealth(g.HealthTimeoutSeconds, g.SettleSeconds); err != nil {
		return g, err
	}
	g.ScanGate = strings.TrimSpace(g.ScanGate)
	if g.ScanGate == "" {
		g.ScanGate = ScanGateOff
	}
	switch g.ScanGate {
	case ScanGateOff, ScanGateNoNewCritical, ScanGateNoNewHigh:
	default:
		return g, ErrInvalidScanGate
	}
	if g.MinImageAgeHours < 0 || g.MinImageAgeHours > MaxImageAgeHours {
		return g, ErrInvalidImageAge
	}
	return g, nil
}

// migrateLegacyGates moves gates an earlier build stored as settings rows into the
// update_policies columns, then deletes the rows; it is a no-op once they are gone.
func migrateLegacyGates(ctx context.Context, db *sql.DB) (int, error) {
	found, err := readLegacyGates(ctx, db)
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, l := range found { // bounded by the LIMIT above
		if l.ok {
			if _, err := db.ExecContext(ctx,
				`UPDATE update_policies SET min_image_age_hours = ?, scan_gate = ? WHERE id = ?`,
				l.gates.MinImageAgeHours, l.gates.ScanGate, l.policyID); err != nil {
				return moved, fmt.Errorf("moving gates of policy %s: %w", l.policyID, err)
			}
			moved++
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, l.key); err != nil {
			return moved, fmt.Errorf("deleting legacy gate row %s: %w", l.key, err)
		}
	}
	return moved, nil
}

type legacyGate struct {
	key, policyID string
	gates         PolicyGates
	ok            bool
}

// readLegacyGates reads every gate row before migrateLegacyGates writes, so the
// rows are closed before the same connection is asked to update.
func readLegacyGates(ctx context.Context, db *sql.DB) ([]legacyGate, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT key, value FROM settings WHERE category = ? AND key LIKE ? LIMIT 1000`,
		containerUpdateCategory, containerUpdateGatePrefix+"%")
	if err != nil {
		return nil, fmt.Errorf("reading legacy update policy gates: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var found []legacyGate
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scanning legacy update policy gate: %w", err)
		}
		g, ok := decodeGates(value)
		found = append(found, legacyGate{key: key, policyID: strings.TrimPrefix(key, containerUpdateGatePrefix), gates: g, ok: ok})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating legacy update policy gates: %w", err)
	}
	return found, nil
}

// decodeGates reads a stored row; an unreadable or out-of-range row is reported
// as not ok so it is dropped rather than copied.
func decodeGates(value string) (PolicyGates, bool) {
	var g PolicyGates
	if json.Unmarshal([]byte(value), &g) != nil {
		return PolicyGates{}, false
	}
	g, err := normalizeGates(g)
	return g, err == nil
}

// RunnerSettings is the master switch for scheduled container updates. It is off
// until an operator turns it on, so policies stored before the runner existed do
// not start replacing containers the moment McHarbor is upgraded.
type RunnerSettings struct {
	Enabled bool `json:"enabled"`
	// Attached is false when the server started without the runner wired; nothing
	// runs then, whatever Enabled says.
	Attached bool `json:"attached"`
}

// runnerEnabled reads the master switch; a missing row means off.
func runnerEnabled(ctx context.Context, db *sql.DB) (bool, error) {
	var value string
	err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, containerUpdateRunnerKey).Scan(&value)
	if errNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("loading container update runner switch: %w", err)
	}
	return value == "true", nil
}

// setRunnerEnabled writes the master switch.
func setRunnerEnabled(ctx context.Context, db *sql.DB, enabled bool) error {
	value := "false"
	if enabled {
		value = "true"
	}
	return upsertCategorySetting(ctx, db, containerUpdateRunnerKey, value)
}

func upsertCategorySetting(ctx context.Context, db *sql.DB, key, value string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.ExecContext(ctx,
		`INSERT INTO settings (id, category, key, value, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at, category = excluded.category`,
		xid.New().String(), containerUpdateCategory, key, value, now, now)
	if err != nil {
		return fmt.Errorf("saving setting %s: %w", key, err)
	}
	return nil
}
