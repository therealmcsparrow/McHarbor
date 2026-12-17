// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// The module's rows in the settings table. They are read here rather than through a
// core/settings field because core/settings is linked by plugins and must not grow.
const (
	RetentionKey     = "availability.retention_days"
	heartbeatKey     = "availability.last_reconcile_at"
	settingsCategory = "availability"
)

// Retention bounds: a week is the least that makes a 7 d figure meaningful, two years
// the most a span table of transitions should be asked to hold.
const (
	DefaultRetentionDays = 90
	MinRetentionDays     = 7
	MaxRetentionDays     = 730
)

// ErrRetentionOutOfRange refuses a retention outside the bounds above.
var ErrRetentionOutOfRange = errors.New("availability: retention outside 7..730 days")

func readSetting(ctx context.Context, database *sql.DB, key string) (string, bool) {
	var raw string
	if err := database.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ? LIMIT 1`, key).Scan(&raw); err != nil {
		return "", false
	}
	return raw, true
}

func writeSetting(ctx context.Context, database *sql.DB, key, value string) error {
	now := formatTime(time.Now())
	return db.TxContext(ctx, database, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE settings SET value = ?, category = ?, updated_at = ? WHERE key = ?`, value, settingsCategory, now, key)
		if err != nil {
			return fmt.Errorf("updating setting %s: %w", key, err)
		}
		if db.RowsAffected(res) > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (id, key, value, category, updated_at) VALUES (?, ?, ?, ?, ?)`,
			xid.New().String(), key, value, settingsCategory, now); err != nil {
			return fmt.Errorf("inserting setting %s: %w", key, err)
		}
		return nil
	})
}

// ReadRetentionDays returns the configured retention, the default when unset or
// unreadable, and a value written past the bounds by hand held to them.
func ReadRetentionDays(ctx context.Context, database *sql.DB) int {
	raw, ok := readSetting(ctx, database, RetentionKey)
	if !ok {
		return DefaultRetentionDays
	}
	days, err := strconv.Atoi(raw)
	if err != nil {
		return DefaultRetentionDays
	}
	return min(max(days, MinRetentionDays), MaxRetentionDays)
}

// WriteRetentionDays stores the retention after checking its bounds.
func WriteRetentionDays(ctx context.Context, database *sql.DB, days int) error {
	if days < MinRetentionDays || days > MaxRetentionDays {
		return ErrRetentionOutOfRange
	}
	return writeSetting(ctx, database, RetentionKey, strconv.Itoa(days))
}

func readHeartbeat(ctx context.Context, database *sql.DB) (time.Time, bool) {
	raw, ok := readSetting(ctx, database, heartbeatKey)
	if !ok {
		return time.Time{}, false
	}
	t, err := parseTime(raw)
	return t, err == nil
}

func writeHeartbeat(ctx context.Context, database *sql.DB, at time.Time) error {
	return writeSetting(ctx, database, heartbeatKey, formatTime(at))
}
