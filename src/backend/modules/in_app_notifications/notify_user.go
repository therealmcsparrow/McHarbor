// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
)

// recipientCondition keeps a personal notice out of every other user's inbox; a row with no
// recipient is a broadcast, which is what every notice was before recipients existed. It
// carries one `?` placeholder, the caller's user id.
const recipientCondition = ` AND (n.recipient_user_id IS NULL OR n.recipient_user_id = ?)`

// userNotifier adapts the service to the usernotice contract.
type userNotifier struct {
	s *Service
}

// UserNotifier returns the usernotice.Notifier this module provides to other modules.
func (s *Service) UserNotifier() usernotice.Notifier {
	return userNotifier{s: s}
}

// NotifyUser stores n as a notification only userID sees.
func (u userNotifier) NotifyUser(ctx context.Context, userID string, n usernotice.Notice) error {
	if strings.TrimSpace(userID) == "" {
		return usernotice.ErrNoRecipient
	}
	if n.Title == "" || n.Message == "" {
		return nil
	}
	level := n.Level
	if level == "" {
		level = "info"
	}
	itemKey := n.ItemKey
	if !notifyprefs.Known(itemKey) {
		itemKey = notifyprefs.ItemFor(n.EntityType, n.Action)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := u.s.db.ExecContext(ctx,
		`INSERT INTO in_app_notifications
		 (id, level, title, message, action, entity_type, entity_id, item_key, recipient_user_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		xid.New().String(), level, n.Title, n.Message,
		nullIfEmpty(n.Action), nullIfEmpty(n.EntityType), nullIfEmpty(n.EntityID),
		itemKey, userID, now, now,
	); err != nil {
		return fmt.Errorf("inserting personal in-app notification: %w", err)
	}
	return nil
}

func nullIfEmpty(v string) any {
	if v == "" {
		return nil
	}
	return v
}
