// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package usernotice is the contract a module uses to put an in-app notification in one
// user's inbox, without importing the in-app notifications module.
//
// Layer: platform.
package usernotice

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ErrNoRecipient refuses a notice with no user, because the store treats a missing recipient
// as a broadcast and a personal notice must never reach everyone.
var ErrNoRecipient = errors.New("usernotice: a per-user notice needs a recipient")

// Notice is one notification for one user. ItemKey is the notification-preference item, so
// the user's and the administrator's preferences apply to it like any other notice.
type Notice struct {
	Level      string
	Title      string
	Message    string
	Action     string
	EntityType string
	EntityID   string
	ItemKey    string
}

// Notifier stores a notice visible only to userID.
type Notifier interface {
	NotifyUser(ctx context.Context, userID string, n Notice) error
}

// Key names the per-user notifier; the in-app notifications module provides it.
var Key = module.NewKey[Notifier]("usernotice")

// Send delivers n to userID through notifier. A nil notifier means the in-app module is not
// linked, which sends nothing and is not an error.
func Send(ctx context.Context, notifier Notifier, userID string, n Notice) error {
	if notifier == nil {
		return nil
	}
	if strings.TrimSpace(userID) == "" {
		return ErrNoRecipient
	}
	if err := notifier.NotifyUser(ctx, userID, n); err != nil {
		return fmt.Errorf("sending notice to user %s: %w", userID, err)
	}
	return nil
}
