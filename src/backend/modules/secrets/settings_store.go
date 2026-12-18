// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/inapp"
	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
)

// soloRevealKey is the secrets_meta row holding the solo-reveal switch. The table belongs to this
// module, which is why the setting lives here and not in core/settings.
const soloRevealKey = "solo_reveal"

// VaultSettings is the installation-wide vault configuration the settings tab edits.
type VaultSettings struct {
	// SoloReveal lets a secrets.manage_global holder reveal without an approved elevation. Every
	// other reveal control (sudo window, reason, rate limit, audit, notice) still applies.
	SoloReveal bool `json:"soloReveal"`
}

// SettingsStore reads and writes the vault settings in secrets_meta.
type SettingsStore struct {
	db *sql.DB
}

// NewSettingsStore builds the store over the application database.
func NewSettingsStore(db *sql.DB) *SettingsStore { return &SettingsStore{db: db} }

// Load returns the settings; a missing row is the default, which is solo reveal off.
func (s *SettingsStore) Load(ctx context.Context) (VaultSettings, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM secrets_meta WHERE id = ?", soloRevealKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return VaultSettings{}, nil
	}
	if err != nil {
		return VaultSettings{}, fmt.Errorf("reading the solo-reveal setting: %w", err)
	}
	return VaultSettings{SoloReveal: value == "on"}, nil
}

// SetSoloReveal stores the switch.
func (s *SettingsStore) SetSoloReveal(ctx context.Context, on bool) error {
	value := "off"
	if on {
		value = "on"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO secrets_meta (id, value, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at
	`, soloRevealKey, value, now, now); err != nil {
		return fmt.Errorf("saving the solo-reveal setting: %w", err)
	}
	return nil
}

// NotifySoloRevealChanged tells every administrator in-app that the switch moved, so turning
// it on is never silent.
func (s *SettingsStore) NotifySoloRevealChanged(ctx context.Context, username string, on bool) error {
	state := "off"
	if on {
		state = "on"
	}
	err := inapp.CreateBroadcastContext(ctx, s.db, inapp.Record{
		Level:      "warning",
		Title:      "Solo reveal turned " + state,
		Message:    username + " turned solo reveal " + state + ": administrators can now " + soloNotice(on) + ".",
		EntityType: "secret_settings",
		EntityID:   soloRevealKey,
		ItemKey:    notifyprefs.AreaSecrets + "." + notifyprefs.ActionUpdated,
	})
	if err != nil {
		return fmt.Errorf("insert solo-reveal notification: %w", err)
	}
	return nil
}

func soloNotice(on bool) string {
	if on {
		return "read secret values without a second person approving"
	}
	return "read secret values only through an approved elevation"
}
