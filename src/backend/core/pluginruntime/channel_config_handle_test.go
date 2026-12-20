// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// fakeConfigSource holds two channels: "a-1" of the plugin's own type, "b-1" of another's.
type fakeConfigSource struct {
	decrypts int
}

func (f *fakeConfigSource) Send(context.Context, string, string, CommsDispatchMessage) error {
	return nil
}

func (f *fakeConfigSource) Channels(context.Context) []CommsChannelInfo { return nil }

func (f *fakeConfigSource) ChannelTypeOf(_ context.Context, id string) (string, error) {
	switch id {
	case "a-1":
		return "ticket_a", nil
	case "b-1":
		return "ticket_b", nil
	}
	return "", ErrCommsChannelNotFound
}

func (f *fakeConfigSource) DecryptedChannelConfig(_ context.Context, slug, id string) (map[string]string, error) {
	f.decrypts++
	return map[string]string{"api_token": "tok-" + id + "-" + slug}, nil
}

// plainCommsSource is an older host's bridge: it sends but cannot hand out a config.
type plainCommsSource struct{}

func (plainCommsSource) Send(context.Context, string, string, CommsDispatchMessage) error { return nil }
func (plainCommsSource) Channels(context.Context) []CommsChannelInfo                      { return nil }

// grantDeps grants exactly the keys listed.
type grantDeps struct {
	grant map[string]bool
	asked []string
}

func (d *grantDeps) HasPermissionInContext(_ context.Context, userID, envID, perm string) (bool, error) {
	d.asked = append(d.asked, userID+"|"+envID+"|"+perm)
	return d.grant[perm], nil
}

// pluginChannelConfigReader is what the comm plugins declare on their side.
type pluginChannelConfigReader interface {
	ChannelConfig(ctx context.Context, channelID, permission string) (map[string]string, error)
}

const testUseKey = "channels.use_comm_ticket_a"

func newConfigHandle(source CommsDispatchSource, grant ...string) (plugin.CommsHandle, *grantDeps) {
	deps := &grantDeps{grant: map[string]bool{}}
	for _, k := range grant {
		deps.grant[k] = true
	}
	owners := map[string]string{"ticket_a": "comm-ticket-a", "ticket_b": "comm-ticket-b"}
	h := commsHandleFor(source, "comm-ticket-a")
	h.(*commsAdapter).config = &channelConfigGate{
		perms: deps, ownKeys: []string{testUseKey}, owner: func(t string) string { return owners[t] },
	}
	return h, deps
}

func callerCtx(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id, Username: id})
}

func configCode(t *testing.T, err error) string {
	t.Helper()
	var coded interface{ ChannelConfigCode() string }
	if !errors.As(err, &coded) {
		t.Fatalf("error %v carries no ChannelConfigCode", err)
	}
	return coded.ChannelConfigCode()
}

func TestChannelConfigReturnsOwnChannelToPermittedCaller(t *testing.T) {
	src := &fakeConfigSource{}
	h, deps := newConfigHandle(src, testUseKey)
	reader, ok := h.(pluginChannelConfigReader)
	if !ok {
		t.Fatal("the comms handle does not satisfy the plugin-declared ChannelConfig interface")
	}
	cfg, err := reader.ChannelConfig(callerCtx("u1"), "a-1", testUseKey)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["api_token"] != "tok-a-1-comm-ticket-a" {
		t.Fatalf("config %v", cfg)
	}
	if len(deps.asked) != 1 || deps.asked[0] != "u1||"+testUseKey {
		t.Fatalf("permission asked %v, want the caller's global key", deps.asked)
	}
}

func TestChannelConfigRefusesAnotherPluginsChannelType(t *testing.T) {
	src := &fakeConfigSource{}
	h, _ := newConfigHandle(src, testUseKey)
	_, err := h.(pluginChannelConfigReader).ChannelConfig(callerCtx("u1"), "b-1", testUseKey)
	if got := configCode(t, err); got != "not_found" {
		t.Fatalf("code %q, want not_found, so the id is not revealed", got)
	}
	if !errors.Is(err, errChannelTypeNotOwned) {
		t.Fatalf("the server-side cause %v does not name the reason", err)
	}
	if src.decrypts != 0 {
		t.Fatal("another plugin's channel was decrypted before the refusal")
	}
}

func TestChannelConfigRefusesWithoutPermission(t *testing.T) {
	src := &fakeConfigSource{}
	h, _ := newConfigHandle(src)
	_, err := h.(pluginChannelConfigReader).ChannelConfig(callerCtx("u1"), "a-1", testUseKey)
	if got := configCode(t, err); got != "denied" {
		t.Fatalf("code %q, want denied", got)
	}
	if src.decrypts != 0 {
		t.Fatal("decrypted for a caller without the key")
	}
}

func TestChannelConfigRefusesWithoutAuthenticatedCaller(t *testing.T) {
	src := &fakeConfigSource{}
	h, _ := newConfigHandle(src, testUseKey)
	_, err := h.(pluginChannelConfigReader).ChannelConfig(context.Background(), "a-1", testUseKey)
	if got := configCode(t, err); got != "denied" {
		t.Fatalf("code %q, want denied", got)
	}
}

// A plugin may gate the read only on a key it adds itself, never on a host key a user is likely to hold.
func TestChannelConfigRefusesAKeyThePluginDoesNotOwn(t *testing.T) {
	src := &fakeConfigSource{}
	h, deps := newConfigHandle(src, "communications.view")
	_, err := h.(pluginChannelConfigReader).ChannelConfig(callerCtx("u1"), "a-1", "communications.view")
	if got := configCode(t, err); got != "denied" {
		t.Fatalf("code %q, want denied", got)
	}
	if len(deps.asked) != 0 || src.decrypts != 0 {
		t.Fatal("a foreign key reached the permission check or the decrypt")
	}
}

func TestChannelConfigUnknownChannelIsNotFound(t *testing.T) {
	h, _ := newConfigHandle(&fakeConfigSource{}, testUseKey)
	_, err := h.(pluginChannelConfigReader).ChannelConfig(callerCtx("u1"), "nope", testUseKey)
	if got := configCode(t, err); got != "not_found" {
		t.Fatalf("code %q, want not_found", got)
	}
}

// A host bridge without the config half still satisfies the interface, and answers unavailable.
func TestChannelConfigOnABridgeWithoutConfigIsUnavailable(t *testing.T) {
	h, _ := newConfigHandle(plainCommsSource{}, testUseKey)
	_, err := h.(pluginChannelConfigReader).ChannelConfig(callerCtx("u1"), "a-1", testUseKey)
	if got := configCode(t, err); got != "unavailable" {
		t.Fatalf("code %q, want unavailable", got)
	}
}

func TestPermissionKeysListsOnlyAddedKeys(t *testing.T) {
	got := permissionKeys([]plugin.PermissionDecl{{Key: " channels.use_x "}, {Key: ""}})
	if len(got) != 1 || got[0] != "channels.use_x" {
		t.Fatalf("keys %v", got)
	}
}

// With no comms bridge wired the plugin gets no handle at all, so its assertion fails cleanly.
func TestCommsHandleIsNilWithoutABridge(t *testing.T) {
	if h := (&Runtime{}).commsHandle("comm-ticket-a", []string{testUseKey}); h != nil {
		t.Fatalf("handle %T, want nil", h)
	}
}

// A registry that never saw the type names no owner, so the gate refuses rather than guessing.
func TestNotificationOriginOfUnknownTypeIsEmpty(t *testing.T) {
	var nilRegistry *adapterRegistry
	if got := nilRegistry.notificationOriginOf("ticket_a"); got != "" {
		t.Fatalf("origin %q", got)
	}
}
