// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// SettingStepUpParkExpiry is the settings key holding how many minutes a parked step-up call stays
// decidable and runnable.
const SettingStepUpParkExpiry = "approvals.step_up_park_expiry_minutes"

// settingsCategory groups this module's rows in the settings table.
const settingsCategory = "approvals"

// Bounds of the parked step-up expiry, in minutes: an operator needs a quarter of an hour to notice
// and step up, and three days is the longest a destructive call should stay open.
const (
	StepUpParkExpiryDefault = 60
	StepUpParkExpiryMin     = 15
	StepUpParkExpiryMax     = 72 * 60
)

// ErrSettingOutOfRange refuses a parked step-up expiry outside StepUpParkExpiryMin..StepUpParkExpiryMax.
var ErrSettingOutOfRange = errors.New("approvals: parked step-up expiry out of range")

// Settings is the approvals module's own configuration, with the bounds the UI shows.
type Settings struct {
	StepUpParkExpiryMinutes int `json:"stepUpParkExpiryMinutes"`
	DefaultMinutes          int `json:"defaultMinutes"`
	MinMinutes              int `json:"minMinutes"`
	MaxMinutes              int `json:"maxMinutes"`
}

// SettingsInput is the body of PUT /approvals/settings.
type SettingsInput struct {
	StepUpParkExpiryMinutes int `json:"stepUpParkExpiryMinutes"`
}

// StepUpParkExpiry returns the configured expiry of a parked step-up call; an absent, unreadable or
// hand-written out-of-range value reads as the default or is held to the bounds.
func (s *Service) StepUpParkExpiry(ctx context.Context) (time.Duration, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ? LIMIT 1`, SettingStepUpParkExpiry).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return StepUpParkExpiryDefault * time.Minute, nil
	}
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", SettingStepUpParkExpiry, err)
	}
	minutes, convErr := strconv.Atoi(strings.TrimSpace(raw.String))
	if convErr != nil {
		return StepUpParkExpiryDefault * time.Minute, nil //nolint:nilerr // a hand-edited non-number reads as the default
	}
	return time.Duration(min(max(minutes, StepUpParkExpiryMin), StepUpParkExpiryMax)) * time.Minute, nil
}

// Settings returns the module's configuration.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	d, err := s.StepUpParkExpiry(ctx)
	if err != nil {
		return Settings{}, err
	}
	return Settings{StepUpParkExpiryMinutes: int(d / time.Minute), DefaultMinutes: StepUpParkExpiryDefault,
		MinMinutes: StepUpParkExpiryMin, MaxMinutes: StepUpParkExpiryMax}, nil
}

// UpdateSettings validates and stores in; requests already parked keep the expiry they were given.
func (s *Service) UpdateSettings(ctx context.Context, in SettingsInput) (Settings, error) {
	if in.StepUpParkExpiryMinutes < StepUpParkExpiryMin || in.StepUpParkExpiryMinutes > StepUpParkExpiryMax {
		return Settings{}, ErrSettingOutOfRange
	}
	value := strconv.Itoa(in.StepUpParkExpiryMinutes)
	now := s.stamp()
	err := db.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE settings SET value = ?, category = ?, updated_at = ? WHERE key = ?`,
			value, settingsCategory, now, SettingStepUpParkExpiry)
		if err != nil {
			return fmt.Errorf("updating %s: %w", SettingStepUpParkExpiry, err)
		}
		if db.RowsAffected(res) > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (id, key, value, category, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			xid.New().String(), SettingStepUpParkExpiry, value, settingsCategory, now, now); err != nil {
			return fmt.Errorf("inserting %s: %w", SettingStepUpParkExpiry, err)
		}
		return nil
	})
	if err != nil {
		return Settings{}, err
	}
	return s.Settings(ctx)
}
