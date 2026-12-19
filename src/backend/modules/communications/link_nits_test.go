// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"errors"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestChannelWithoutAuthorizerSavesButRefusesLinks pins that a service built with
// no authorizer still saves a channel that changes no link, and refuses only the
// saves that would change one.
func TestChannelWithoutAuthorizerSavesButRefusesLinks(t *testing.T) {
	f := newChannelFixture(t)
	f.svc.WithAuthorizer(allowAll{})
	plain, _, err := f.svc.Create(f.ctx, "user1", CreateChannelInput{
		Name: "Ops mail", ChannelType: "mailer", Config: map[string]string{"host": "mail.invalid", "password": "own"},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.svc.vault = coresecrets.NewService(f.db, f.svc.enc, nil)

	renamed := "Renamed"
	if got, _, err := f.svc.Update(f.ctx, "user1", plain.ID, UpdateChannelInput{Name: &renamed}); err != nil || got == nil || got.Name != renamed {
		t.Fatalf("a save that changes no link without an authorizer = %v, %v", got, err)
	}
	if _, _, err := f.svc.Update(f.ctx, "user1", plain.ID, UpdateChannelInput{
		ConfigLinks: map[string]string{"password": f.secret.ID},
	}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("a link without an authorizer: err = %v, want ErrLinkScopeDenied", err)
	}
	if _, _, err := f.svc.Update(f.ctx, "user1", plain.ID, UpdateChannelInput{
		Config: map[string]string{"password": "${secret:SMTP_PW}"},
	}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("a reference without an authorizer: err = %v, want ErrLinkScopeDenied", err)
	}
}

// TestChannelReferenceWithPluginNotLoadedStaysLiteral pins the documented limit: with
// the channel's plugin not loaded no field is known to be secret, so a typed
// reference is stored as the literal text and never becomes a link.
func TestChannelReferenceWithPluginNotLoadedStaysLiteral(t *testing.T) {
	f := newChannelFixture(t)
	f.svc.SetPluginRuntime(nil)
	ch, _, err := f.svc.Create(f.ctx, "user1", CreateChannelInput{
		Name: "Ops mail", ChannelType: "mailer", Config: map[string]string{"password": "${secret:SMTP_PW}"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.storedConfig(t, ch.ID)["password"]; got != "${secret:SMTP_PW}" {
		t.Errorf("stored password = %q, want the reference text verbatim", got)
	}
	if f.linkRefs(t, ch.ID) != 0 {
		t.Error("a reference with no plugin loaded became a link")
	}
}

// TestChannelWithoutVaultDropsTheReservedLinksKey pins that a crafted
// `__vault_links` value never reaches storage when there is no vault to check it.
func TestChannelWithoutVaultDropsTheReservedLinksKey(t *testing.T) {
	f := newChannelFixture(t)
	f.svc.vault = nil
	out, err := f.svc.applyLinks(f.ctx, "user1", channelOwner("c1", "x"), "mailer",
		map[string]string{"host": "h", coresecrets.ConfigLinksKey: `{"password":"s1"}`}, nil, coresecrets.ConfigLinkRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, has := out[coresecrets.ConfigLinksKey]; has || out["host"] != "h" {
		t.Errorf("applyLinks = %v, want host kept and the reserved key dropped", out)
	}
}

// TestChannelWithoutVaultSavesUnlinkedConfig pins the same split when the
// service has no vault at all: only link-changing saves are refused.
func TestChannelWithoutVaultSavesUnlinkedConfig(t *testing.T) {
	f := newChannelFixture(t)
	plain, _, err := f.svc.Create(f.ctx, "user1", CreateChannelInput{
		Name: "Ops mail", ChannelType: "mailer", Config: map[string]string{"host": "mail.invalid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.svc.vault = nil

	renamed := "Renamed"
	if got, _, err := f.svc.Update(f.ctx, "user1", plain.ID, UpdateChannelInput{Name: &renamed}); err != nil || got == nil || got.Name != renamed {
		t.Fatalf("a save that changes no link without a vault = %v, %v", got, err)
	}
	if _, _, err := f.svc.Update(f.ctx, "user1", plain.ID, UpdateChannelInput{
		ConfigLinks: map[string]string{"password": f.secret.ID},
	}); !errors.Is(err, errVaultUnavailable) {
		t.Fatalf("a link without a vault: err = %v, want errVaultUnavailable", err)
	}
}
