// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
)

// usePermission is the key this plugin adds; the CLI routes are gated on it, and the host checks
// the caller holds it again before it hands over a channel's config.
const usePermission = "channels.use_comm_jira_service_management"

// channelConfigReader is the host's channel-config handle, asserted on HostContext.Comms. It is
// declared here with builtin types, so the plugin ABI grows no type for it, and an older host's
// comms handle simply fails the assertion.
type channelConfigReader interface {
	ChannelConfig(ctx context.Context, channelID, permission string) (map[string]string, error)
}

// The reasons a channel config cannot be read, each answered with its own code.
var (
	errHostTooOld         = errors.New("this McHarbor host cannot hand a plugin a channel config")
	errChannelDenied      = errors.New("channel config refused")
	errChannelNotFound    = errors.New("channel not found")
	errChannelUnavailable = errors.New("channel config unavailable")
)

// readChannelConfig reads one channel's decrypted config through the host handle on behalf of the
// request's caller. The map stays in this process: it is never logged or written to a response.
func readChannelConfig(ctx context.Context, comms any, channelID string) (map[string]string, error) {
	reader, ok := comms.(channelConfigReader)
	if !ok || reader == nil {
		return nil, errHostTooOld
	}
	cfg, err := reader.ChannelConfig(ctx, channelID, usePermission)
	if err == nil {
		return cfg, nil
	}
	var coded interface{ ChannelConfigCode() string }
	if !errors.As(err, &coded) {
		return nil, fmt.Errorf("%w: %w", errChannelUnavailable, err)
	}
	switch coded.ChannelConfigCode() {
	case "denied":
		return nil, errChannelDenied
	case "not_found":
		// The host's cause (an unknown id, or a channel of another plugin's type) stays in the log only.
		return nil, fmt.Errorf("%w: %w", errChannelNotFound, err)
	}
	return nil, fmt.Errorf("%w: %w", errChannelUnavailable, err)
}
