// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// channelsTable is the config-link owner table the vault records links against.
const channelsTable = "communication_channels"

// linkResourceType is the resource_type of a channel's link reference rows.
const linkResourceType = "link:" + channelsTable

// errVaultUnavailable means the service was built without encryption, so it
// has no vault to check or resolve a link with.
var errVaultUnavailable = errors.New("communications: no secrets vault configured")

// WithAuthorizer gives the service the secrets.use check a config link needs;
// reads and own-value writes work without it.
func (s *Service) WithAuthorizer(a secrets.Authorizer) *Service {
	if a != nil && s.db != nil && s.enc != nil {
		s.vault = secrets.NewService(s.db, s.enc, a)
	}
	return s
}

func channelOwner(id, name string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: channelsTable, RowID: id, RowName: name}
}

// secretFieldKeys lists the fields the channel's schema declares secret, the
// only ones a link may fill. The name heuristic is deliberately not used here.
func (s *Service) secretFieldKeys(channelType string) []string {
	keys := make([]string, 0, 4)
	for k := range s.schemaSecretKeys(channelType) {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func linkRequest(links map[string]string, unlinks []string) secrets.ConfigLinkRequest {
	req := secrets.ConfigLinkRequest{}
	if len(links) > 0 {
		req.Link = make(map[string]string, len(links))
		for k, v := range links {
			req.Link[normalizeConfigKey(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	for _, f := range unlinks {
		req.Unlink = append(req.Unlink, normalizeConfigKey(strings.TrimSpace(f)))
	}
	return req
}

// applyLinks turns the config a save would write into the one it stores:
// links checked and recorded under the reserved key, linked fields' values gone.
func (s *Service) applyLinks(
	ctx context.Context, userID string, owner secrets.LinkTarget, channelType string,
	incoming, stored map[string]string, req secrets.ConfigLinkRequest,
) (map[string]string, error) {
	if s.vault == nil {
		// Without a vault only a save that changes a link is refused; any other
		// save keeps working on the plain config.
		if len(req.Link) > 0 || len(req.Unlink) > 0 {
			return nil, errVaultUnavailable
		}
		for _, key := range s.secretFieldKeys(channelType) {
			if secrets.IsReferenceText(incoming[key]) {
				return nil, errVaultUnavailable
			}
		}
		// The reserved key is never taken from a request: with no vault to check
		// it, a crafted value would be stored as if it were a recorded link.
		out := maps.Clone(incoming)
		delete(out, secrets.ConfigLinksKey)
		return out, nil
	}
	return s.vault.ApplyConfigLinksWith(ctx, userID, owner, s.secretFieldKeys(channelType), incoming, stored, req)
}

// syncLinks records the link references of a save on its transaction; a service
// without a vault has none to record.
func (s *Service) syncLinks(
	ctx context.Context, tx secrets.ConfigLinkDB, owner secrets.LinkTarget, before, after map[string]string,
) ([]secrets.ConfigLinkChange, error) {
	if s.vault == nil {
		return nil, nil
	}
	return s.vault.SyncConfigLinkReferences(ctx, tx, owner, before, after)
}

// resolveChannelConfig is the config a plugin is handed: links replaced by the
// secrets' current values and the reserved key stripped.
func (s *Service) resolveChannelConfig(ctx context.Context, ch *CommunicationChannel, cfg map[string]string) (map[string]string, error) {
	if s.vault == nil {
		if _, linked := cfg[secrets.ConfigLinksKey]; linked {
			return nil, errVaultUnavailable
		}
		return cfg, nil
	}
	resolved, err := s.vault.ResolveConfigLinks(ctx, channelOwner(ch.ID, ch.Name), cfg)
	if err != nil {
		return nil, fmt.Errorf("resolving vault links of channel %q: %w", ch.Name, err)
	}
	return resolved, nil
}

// attachConfigLinks fills the view's ConfigLinks from the stored config. A
// deleted secret shows as missing rather than failing the response.
func (s *Service) attachConfigLinks(ctx context.Context, ch *CommunicationChannel, cfg map[string]string) error {
	if s.vault == nil {
		return nil
	}
	info, err := s.vault.ConfigLinkInfo(ctx, cfg)
	if err != nil {
		return fmt.Errorf("reading vault links of channel %s: %w", ch.ID, err)
	}
	ch.ConfigLinks = info
	return nil
}

// linkErrorStatus maps a link failure onto its i18n code and HTTP status, and
// reports whether err was one.
func linkErrorStatus(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, secrets.ErrLinkScopeDenied):
		return ErrCommChannelLinkScopeDenied, http.StatusForbidden, true
	case errors.Is(err, secrets.ErrConfigLinkConflict):
		return ErrCommChannelLinkAndValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrConfigLinkUnresolved):
		return ErrCommChannelLinkUnresolved, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkSystemSecret), errors.Is(err, secrets.ErrNotLinkable):
		return ErrCommChannelLinkInvalid, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkedSecretMissing):
		return ErrCommChannelLinkedSecretMissing, http.StatusConflict, true
	case errors.Is(err, secrets.ErrNotFound):
		return ErrCommChannelSecretNotFound, http.StatusNotFound, true
	}
	return "", 0, false
}
