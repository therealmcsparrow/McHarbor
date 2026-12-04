// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package notifyprefs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// VisibilityJoins joins the policy and the caller's preference onto a query
// over in_app_notifications aliased as n. It carries one `?` placeholder, the
// user id, which must come after any placeholders that precede it in the SQL.
const VisibilityJoins = ` LEFT JOIN notification_item_policies nip ON nip.item_key = n.item_key
 LEFT JOIN user_notification_preferences unp ON unp.item_key = n.item_key AND unp.user_id = ?`

// VisibilityCondition is the WHERE fragment that hides what the policy turns
// off for everyone or what the user turned off where the policy lets them.
// No policy row means on and changeable, which is today's behaviour.
const VisibilityCondition = ` AND COALESCE(nip.enabled, 1) = 1
 AND (COALESCE(nip.user_changeable, 1) = 0 OR COALESCE(unp.enabled, 1) = 1)`

var (
	// ErrUnknownItem is returned for an item key outside the catalog.
	ErrUnknownItem = errors.New("unknown notification item")
	// ErrItemDisabled is returned when a user sets a preference on an item the policy turned off.
	ErrItemDisabled = errors.New("notification item is turned off for everyone")
	// ErrItemLocked is returned when a user sets a preference on an item the policy does not let them change.
	ErrItemLocked = errors.New("notification item is not user-changeable")
)

// Policy is the administrator's setting for one item.
type Policy struct {
	Enabled        bool
	UserChangeable bool
}

// DefaultPolicy is what an item with no stored row means.
var DefaultPolicy = Policy{Enabled: policyDefaultEnabled, UserChangeable: true}

// Effective resolves visibility for one item: off for everyone hides it, a
// locked item is shown whatever the user chose, otherwise the user's choice
// (nil means they never chose) decides and defaults to shown.
func Effective(p Policy, userPref *bool) bool {
	if !p.Enabled {
		return false
	}
	if !p.UserChangeable || userPref == nil {
		return true
	}
	return *userPref
}

// PolicyChange is one item of a policy update. UserChangeable nil leaves the
// stored value alone, and it is ignored while the item is off.
type PolicyChange struct {
	Item           string
	Enabled        bool
	UserChangeable *bool
}

// PreferenceChange is one item of a user's preference update.
type PreferenceChange struct {
	Item    string
	Enabled bool
}

// Store reads and writes policies and preferences.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store over db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Policies returns every stored policy keyed by item; items without a row are absent.
func (s *Store) Policies(ctx context.Context) (map[string]Policy, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item_key, enabled, user_changeable FROM notification_item_policies LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing notification policies: %w", err)
	}
	defer closeRows(rows)
	out := map[string]Policy{}
	for rows.Next() {
		var key string
		var enabled, changeable int
		if err := rows.Scan(&key, &enabled, &changeable); err != nil {
			return nil, fmt.Errorf("scanning notification policy: %w", err)
		}
		out[key] = Policy{Enabled: enabled != 0, UserChangeable: changeable != 0}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating notification policies: %w", err)
	}
	return out, nil
}

// Preferences returns the user's stored choices keyed by item.
func (s *Store) Preferences(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item_key, enabled FROM user_notification_preferences WHERE user_id = ? LIMIT 1000`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing notification preferences: %w", err)
	}
	defer closeRows(rows)
	out := map[string]bool{}
	for rows.Next() {
		var key string
		var enabled int
		if err := rows.Scan(&key, &enabled); err != nil {
			return nil, fmt.Errorf("scanning notification preference: %w", err)
		}
		out[key] = enabled != 0
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating notification preferences: %w", err)
	}
	return out, nil
}

// SavePolicies applies changes atomically. A row equal to the default (on and
// changeable) is deleted so the table holds only deviations.
func (s *Store) SavePolicies(ctx context.Context, changes []PolicyChange) error {
	for _, c := range changes {
		if !Known(c.Item) {
			return fmt.Errorf("%w: %s", ErrUnknownItem, c.Item)
		}
	}
	current, err := s.Policies(ctx)
	if err != nil {
		return err
	}
	return coredb.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		now := time.Now().UTC().Format(time.RFC3339)
		for _, c := range changes {
			p, ok := current[c.Item]
			if !ok {
				p = DefaultPolicy
			}
			p.Enabled = c.Enabled
			if c.Enabled && c.UserChangeable != nil {
				p.UserChangeable = *c.UserChangeable
			}
			if p == DefaultPolicy {
				if _, err := tx.ExecContext(ctx, `DELETE FROM notification_item_policies WHERE item_key = ?`, c.Item); err != nil {
					return fmt.Errorf("resetting notification policy: %w", err)
				}
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO notification_item_policies (id, item_key, enabled, user_changeable, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?)
				 ON CONFLICT(item_key) DO UPDATE SET enabled = excluded.enabled,
				   user_changeable = excluded.user_changeable, updated_at = excluded.updated_at`,
				xid.New().String(), c.Item, boolInt(p.Enabled), boolInt(p.UserChangeable), now, now); err != nil {
				return fmt.Errorf("saving notification policy: %w", err)
			}
		}
		return nil
	})
}

// SavePreferences applies a user's choices after checking each against the
// policy; nothing is written when any item is refused. An "on" choice deletes
// the row because on is the default.
func (s *Store) SavePreferences(ctx context.Context, userID string, changes []PreferenceChange) error {
	policies, err := s.Policies(ctx)
	if err != nil {
		return err
	}
	for _, c := range changes {
		if !Known(c.Item) {
			return fmt.Errorf("%w: %s", ErrUnknownItem, c.Item)
		}
		p, ok := policies[c.Item]
		if !ok {
			p = DefaultPolicy
		}
		if !p.Enabled {
			return fmt.Errorf("%w: %s", ErrItemDisabled, c.Item)
		}
		if !p.UserChangeable {
			return fmt.Errorf("%w: %s", ErrItemLocked, c.Item)
		}
	}
	return coredb.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		now := time.Now().UTC().Format(time.RFC3339)
		for _, c := range changes {
			if c.Enabled {
				if _, err := tx.ExecContext(ctx, `DELETE FROM user_notification_preferences WHERE user_id = ? AND item_key = ?`, userID, c.Item); err != nil {
					return fmt.Errorf("resetting notification preference: %w", err)
				}
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO user_notification_preferences (id, user_id, item_key, enabled, created_at, updated_at)
				 VALUES (?, ?, ?, 0, ?, ?)
				 ON CONFLICT(user_id, item_key) DO UPDATE SET enabled = 0, updated_at = excluded.updated_at`,
				xid.New().String(), userID, c.Item, now, now); err != nil {
				return fmt.Errorf("saving notification preference: %w", err)
			}
		}
		return nil
	})
}

// backfillBatch bounds one backfill pass so a large inbox never holds the
// database for long.
const backfillBatch = 500

// BackfillItemKeys stamps item_key on rows written before migration 149, in
// bounded batches; it is idempotent because only empty keys are selected.
func BackfillItemKeys(ctx context.Context, db *sql.DB) (int, error) {
	total := 0
	for {
		rows, err := db.QueryContext(ctx,
			`SELECT id, COALESCE(action, ''), COALESCE(entity_type, '') FROM in_app_notifications
			 WHERE item_key IS NULL OR item_key = '' LIMIT ?`, backfillBatch)
		if err != nil {
			return total, fmt.Errorf("selecting notifications to backfill: %w", err)
		}
		type stamp struct{ id, key string }
		var batch []stamp
		for rows.Next() {
			var id, action, entity string
			if err := rows.Scan(&id, &action, &entity); err != nil {
				closeRows(rows)
				return total, fmt.Errorf("scanning notification to backfill: %w", err)
			}
			batch = append(batch, stamp{id, ItemFor(entity, action)})
		}
		iterErr := rows.Err()
		closeRows(rows)
		if iterErr != nil {
			return total, fmt.Errorf("iterating notifications to backfill: %w", iterErr)
		}
		if len(batch) == 0 {
			return total, nil
		}
		err = coredb.TxContext(ctx, db, func(tx *sql.Tx) error {
			for _, b := range batch {
				if _, err := tx.ExecContext(ctx, `UPDATE in_app_notifications SET item_key = ? WHERE id = ?`, b.key, b.id); err != nil {
					return fmt.Errorf("stamping notification item key: %w", err)
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(batch)
		if len(batch) < backfillBatch {
			return total, nil
		}
	}
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func closeRows(rows *sql.Rows) {
	_ = rows.Close() //nolint:errcheck // a failed Close after a finished scan has nothing to recover
}
