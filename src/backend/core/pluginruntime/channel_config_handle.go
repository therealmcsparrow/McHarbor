// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// errChannelTypeNotOwned is the logged cause when a plugin asks for another plugin's channel.
var errChannelTypeNotOwned = errors.New("the channel type is registered by another plugin")

// ErrCommsChannelNotFound is what a CommsConfigSource returns for an id no channel row has.
var ErrCommsChannelNotFound = errors.New("communication channel not found")

// CommsConfigSource is the optional half of a comms bridge that can hand one channel's decrypted
// config to the plugin owning its type. The loader asserts it on the CommsDispatchSource, so a
// host bridge without it simply offers plugins no ChannelConfig.
type CommsConfigSource interface {
	// ChannelTypeOf reads a channel's type without decrypting anything, so every check runs first.
	ChannelTypeOf(ctx context.Context, channelID string) (string, error)
	// DecryptedChannelConfig decrypts the channel's config with its vault links resolved, and
	// audits the read for pluginSlug; the values never reach a log or the audit row.
	DecryptedChannelConfig(ctx context.Context, pluginSlug, channelID string) (map[string]string, error)
}

// ChannelConfigError is what ChannelConfig fails with. ChannelConfigCode is a stable reason a
// plugin maps to its own i18n code by asserting `interface{ ChannelConfigCode() string }`.
type ChannelConfigError struct {
	Code string
	err  error
}

// Error keeps the underlying cause for the server log; it never carries a config value.
func (e *ChannelConfigError) Error() string {
	if e.err == nil {
		return "channel config " + e.Code
	}
	return "channel config " + e.Code + ": " + e.err.Error()
}

// ChannelConfigCode is one of "denied", "not_found" or "unavailable". A channel of another
// plugin's type is "not_found" too, so the handle never reveals that the id exists.
func (e *ChannelConfigError) ChannelConfigCode() string { return e.Code }

// Unwrap exposes the cause to errors.Is on the host side.
func (e *ChannelConfigError) Unwrap() error { return e.err }

// channelConfigGate holds what the comms adapter needs to decide a ChannelConfig call: the
// permission checker, the plugin's own permission keys and who registered each channel type.
type channelConfigGate struct {
	perms   secretsPermissionChecker
	ownKeys []string
	owner   func(channelType string) string
}

// commsHandle is the plugin's comms handle with the channel-config gate attached. It returns the
// plain handle when the host wired no comms bridge.
func (r *Runtime) commsHandle(slug string, ownKeys []string) plugin.CommsHandle {
	h := commsHandleFor(r.host.Comms, slug)
	a, ok := h.(*commsAdapter)
	if !ok {
		return h
	}
	var perms secretsPermissionChecker
	if r.deps != nil {
		perms = r.deps
	}
	a.config = &channelConfigGate{perms: perms, ownKeys: ownKeys, owner: r.adapters.notificationOriginOf}
	return a
}

// permissionKeys lists the keys a manifest adds, the only ones a plugin may gate ChannelConfig on.
func permissionKeys(decls []plugin.PermissionDecl) []string {
	out := make([]string, 0, len(decls))
	for _, d := range decls {
		if k := strings.TrimSpace(d.Key); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// ChannelConfig returns the decrypted config of channelID for the plugin's backend, on behalf of
// the user the host authenticated on ctx.
//
// The plugin names the permission, and it must be one of the plugin's own keys; the user, not the
// plugin, has to hold it. The channel must be of a type this plugin registered, so a plugin cannot
// read another plugin's credentials. Every check runs before the decrypt, and the map is handed to
// the plugin in-process only: it is never logged and never part of a response the host writes.
func (a *commsAdapter) ChannelConfig(ctx context.Context, channelID, permission string) (map[string]string, error) {
	source, ok := a.source.(CommsConfigSource)
	if !ok || a.config == nil {
		return nil, &ChannelConfigError{Code: "unavailable"}
	}
	g := a.config
	permission = strings.TrimSpace(permission)
	if permission == "" || !slices.Contains(g.ownKeys, permission) {
		return nil, &ChannelConfigError{Code: "denied", err: errors.New("the permission is not one this plugin declares")}
	}
	caller := auth.UserFromContext(ctx)
	if caller == nil || strings.TrimSpace(caller.ID) == "" || g.perms == nil {
		return nil, &ChannelConfigError{Code: "denied"}
	}
	allowed, err := g.perms.HasPermissionInContext(ctx, caller.ID, "", permission)
	if err != nil {
		return nil, &ChannelConfigError{Code: "unavailable", err: err}
	}
	if !allowed {
		return nil, &ChannelConfigError{Code: "denied"}
	}

	channelID = strings.TrimSpace(channelID)
	if channelID == "" {
		return nil, &ChannelConfigError{Code: "not_found"}
	}
	channelType, err := source.ChannelTypeOf(ctx, channelID)
	if errors.Is(err, ErrCommsChannelNotFound) {
		return nil, &ChannelConfigError{Code: "not_found", err: err}
	}
	if err != nil {
		return nil, &ChannelConfigError{Code: "unavailable", err: err}
	}
	if g.owner == nil || channelType == "" || g.owner(channelType) != a.slug {
		// The cause stays in Error(), for the server log only; the plugin sees not_found.
		return nil, &ChannelConfigError{Code: "not_found", err: errChannelTypeNotOwned}
	}

	cfg, err := source.DecryptedChannelConfig(ctx, a.slug, channelID)
	if errors.Is(err, ErrCommsChannelNotFound) {
		return nil, &ChannelConfigError{Code: "not_found", err: err}
	}
	if err != nil {
		return nil, &ChannelConfigError{Code: "unavailable", err: err}
	}
	out := make(map[string]string, len(cfg))
	for k, v := range cfg {
		out[k] = v
	}
	return out, nil
}

// notificationOriginOf names the plugin that registered channelType, or "" when none did.
func (a *adapterRegistry) notificationOriginOf(channelType string) string {
	if a == nil {
		return ""
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.notificationOrigin[channelType]
}
