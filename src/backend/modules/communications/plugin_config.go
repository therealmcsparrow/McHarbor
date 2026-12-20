// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ChannelType reads a channel's type without decrypting its config, so a caller can refuse a
// channel before any credential is touched. It returns ErrChannelNotFound for an unknown id.
func (s *Service) ChannelType(ctx context.Context, id string) (string, error) {
	var channelType string
	err := s.db.QueryRowContext(ctx,
		`SELECT channel_type FROM communication_channels WHERE id = ?`, id,
	).Scan(&channelType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrChannelNotFound
	}
	if err != nil {
		return "", fmt.Errorf("reading communication channel %s type: %w", id, err)
	}
	return channelType, nil
}

// AdapterConfig is the config the channel's plugin is handed: decrypted, vault links resolved,
// channel_type and method set and the dispatcher's aliases applied, exactly as a Test or a send
// sees it. A disabled channel is returned too, because a read-only diagnostic is how an operator
// checks a channel before enabling it.
func (s *Service) AdapterConfig(ctx context.Context, id string) (*CommunicationChannel, map[string]string, error) {
	ch, err := s.byID(ctx, id, true)
	if err != nil {
		return nil, nil, err
	}
	if ch == nil {
		return nil, nil, ErrChannelNotFound
	}
	cfg, err := s.adapterConfig(ctx, ch)
	if err != nil {
		return nil, nil, err
	}
	return ch, cfg, nil
}

// adapterConfig resolves ch's stored config into the map its plugin receives. A linked field
// whose secret is gone fails rather than handing the plugin an empty credential.
func (s *Service) adapterConfig(ctx context.Context, ch *CommunicationChannel) (map[string]string, error) {
	cfg, err := s.resolveChannelConfig(ctx, ch, ch.Config)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = map[string]string{}
	}
	cfg["channel_type"] = ch.ChannelType
	if ch.Method != "" {
		cfg["method"] = ch.Method
	}
	// Same normalisation the dispatcher applies before a real send, so a plugin never receives a
	// config the send path would not have given it.
	applyPluginConfigAliases(ch.ChannelType, cfg)
	return cfg, nil
}
