// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/inapp"
	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// reminderRole is the coordinator role that runs the rotation reminder, so one node posts it.
const reminderRole = "secrets-rotation-reminder"

// reminderDigestKey is the secrets_meta row holding the due set the last reminder described.
const reminderDigestKey = "rotation_reminder_digest"

// reminderInterval is how often the due set is checked; a reminder is posted only when it changed.
const reminderInterval = 6 * time.Hour

// Reminder posts the in-app "secrets due" notice. It names counts only, never a secret: the notice
// is a broadcast, and a secret's name may sit in a folder the reader may not view.
type Reminder struct {
	db  *sql.DB
	now func() time.Time
}

// NewReminder builds the reminder over the vault's database.
func NewReminder(db *sql.DB) *Reminder { return &Reminder{db: db, now: time.Now} }

// RunOnce checks the due set and posts a notice when it is non-empty and differs from the last
// one posted; it reports whether it posted.
func (m *Reminder) RunOnce(ctx context.Context) (bool, error) {
	due, err := coresecrets.NewService(m.db, nil, nil).LifecycleDue(ctx, m.now().UTC(), coresecrets.ExpiringWithinDays*24*time.Hour)
	if err != nil {
		return false, err
	}
	counts := map[string]int{}
	keys := make([]string, 0, len(due))
	for _, d := range due {
		counts[d.Kind]++
		keys = append(keys, d.Kind+":"+d.ID)
	}
	sort.Strings(keys)
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	digest := hex.EncodeToString(sum[:])

	var last string
	err = m.db.QueryRowContext(ctx, "SELECT value FROM secrets_meta WHERE id = ?", reminderDigestKey).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("reading the last reminder: %w", err)
	}
	if last == digest {
		return false, nil
	}
	now := m.now().UTC().Format(time.RFC3339)
	if _, err := m.db.ExecContext(ctx, `
		INSERT INTO secrets_meta (id, value, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		reminderDigestKey, digest, now, now); err != nil {
		return false, fmt.Errorf("recording the reminder: %w", err)
	}
	if len(due) == 0 {
		return false, nil
	}
	if err := inapp.CreateBroadcastContext(ctx, m.db, inapp.Record{
		Level:      "warning",
		Title:      "Secrets need attention",
		Message:    reminderMessage(counts),
		EntityType: "secret",
		ItemKey:    notifyprefs.ItemSecretRotation,
	}); err != nil {
		return false, fmt.Errorf("posting the reminder: %w", err)
	}
	return true, nil
}

// reminderMessage is the notice text: counts per kind, no names.
func reminderMessage(counts map[string]int) string {
	var parts []string
	if n := counts[coresecrets.DueRotation]; n > 0 {
		parts = append(parts, strconv.Itoa(n)+" due for rotation")
	}
	if n := counts[coresecrets.DueExpiring]; n > 0 {
		parts = append(parts, strconv.Itoa(n)+" expiring within "+strconv.Itoa(coresecrets.ExpiringWithinDays)+" days")
	}
	if n := counts[coresecrets.DueExpired]; n > 0 {
		parts = append(parts, strconv.Itoa(n)+" expired")
	}
	return "Vault secrets: " + strings.Join(parts, ", ") + ". Review them in Security > Secrets."
}
