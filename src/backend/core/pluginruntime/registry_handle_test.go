// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// fakeRegistries is a host registry table of one row, ghcr.io, under id "reg-1".
type fakeRegistries struct {
	decrypts int
	uses     []string
	useErr   error
}

func (f *fakeRegistries) ViewPermission() string { return "registry.view" }

func (f *fakeRegistries) RegistryByID(_ context.Context, id string) (string, string, bool, error) {
	if id != "reg-1" {
		return "", "", false, nil
	}
	return "https://ghcr.io", "GitHub", true, nil
}

func (f *fakeRegistries) CredentialsByID(_ context.Context, _ string) (string, string, error) {
	f.decrypts++
	return "bot", "s3cret", nil
}

func (f *fakeRegistries) RecordCredentialUse(_ context.Context, userID, environmentID, registryID, registryName, slug, resourceID, resourceName string) error {
	f.uses = append(f.uses, strings.Join([]string{userID, environmentID, registryID, registryName, slug, resourceID, resourceName}, "|"))
	return f.useErr
}

// registryDeps grants exactly the keys listed, in any environment.
type registryDeps struct {
	fakeSecretDeps
	grant map[string]bool
}

func (d *registryDeps) HasPermissionInContext(_ context.Context, userID, envID, perm string) (bool, error) {
	d.asked = append(d.asked, userID+"|"+envID+"|"+perm)
	return d.grant[perm], nil
}

// pluginRegistryResolver is what addon-lxc declares on its side.
type pluginRegistryResolver interface {
	ResolveRegistry(ctx context.Context, userID, environmentID, registryID, imageRef, resourceID, resourceName string) (string, string, error)
}

func newRegistryView(t *testing.T, regs *fakeRegistries, grant ...string) (pluginRegistryResolver, *registryDeps) {
	t.Helper()
	deps := &registryDeps{grant: map[string]bool{}}
	for _, key := range grant {
		deps.grant[key] = true
	}
	handle := withRegistries(secretsFor(&fakeVault{}, deps, "addon-lxc", []string{"secrets.read"}), regs)
	view, ok := handle.(pluginRegistryResolver)
	if !ok {
		t.Fatal("the secrets view does not offer ResolveRegistry to a plugin's own interface")
	}
	return view, deps
}

func secretCode(err error) string {
	var coded interface{ SecretCode() string }
	if errors.As(err, &coded) {
		return coded.SecretCode()
	}
	return ""
}

func TestResolveRegistryNeedsRegistryView(t *testing.T) {
	regs := &fakeRegistries{}
	view, deps := newRegistryView(t, regs, "secrets.view", "secrets.reveal")
	_, _, err := view.ResolveRegistry(asUser(t, "ops"), "ops", "envA", "reg-1", "ghcr.io/acme/app:1.2", "ct1", "web")
	if secretCode(err) != "denied" {
		t.Fatalf("without registry.view: %v, want denied", err)
	}
	if regs.decrypts != 0 || len(regs.uses) != 0 {
		t.Fatal("a denied user still reached the stored login")
	}
	if len(deps.asked) != 1 || deps.asked[0] != "ops|envA|registry.view" {
		t.Fatalf("asked %v, want registry.view for the acting user", deps.asked)
	}
	if _, _, err := view.ResolveRegistry(asUser(t, "ops"), " ", "envA", "reg-1", "ghcr.io/acme/app", "ct1", "web"); secretCode(err) != "denied" {
		t.Fatalf("no user: %v, want denied", err)
	}
}

func TestResolveRegistryNotFound(t *testing.T) {
	regs := &fakeRegistries{}
	view, _ := newRegistryView(t, regs, "registry.view")
	for _, id := range []string{"reg-x", ""} {
		_, _, err := view.ResolveRegistry(asUser(t, "ops"), "ops", "envA", id, "ghcr.io/acme/app", "ct1", "web")
		if secretCode(err) != "not_found" {
			t.Fatalf("%q: %v, want not_found", id, err)
		}
	}
	if regs.decrypts != 0 {
		t.Fatal("a missing row was decrypted")
	}
}

func TestResolveRegistryRefusesAnotherHostBeforeDecrypting(t *testing.T) {
	regs := &fakeRegistries{}
	view, _ := newRegistryView(t, regs, "registry.view")
	for _, ref := range []string{"docker.io/acme/app:1", "alpine", "evil.example/ghcr.io/x", "ghcr.io.evil.example/a", ""} {
		_, _, err := view.ResolveRegistry(asUser(t, "ops"), "ops", "envA", "reg-1", ref, "ct1", "web")
		if secretCode(err) != "host_mismatch" {
			t.Fatalf("%q: %v, want host_mismatch", ref, err)
		}
	}
	if regs.decrypts != 0 || len(regs.uses) != 0 {
		t.Fatal("a mismatched host reached the decrypt or the audit")
	}
}

func TestResolveRegistryAuditsTheUseWithActorAndSlug(t *testing.T) {
	regs := &fakeRegistries{}
	view, _ := newRegistryView(t, regs, "registry.view")
	for _, ref := range []string{"ghcr.io/acme/app:1.2", "GHCR.io/acme/app@sha256:" + strings.Repeat("a", 64)} {
		user, pass, err := view.ResolveRegistry(asUser(t, "ops"), "ops", "envA", "reg-1", ref, "ct1", "web")
		if err != nil || user != "bot" || pass != "s3cret" {
			t.Fatalf("%q: %q %q %v", ref, user, pass, err)
		}
	}
	if len(regs.uses) != 2 || regs.uses[0] != "ops|envA|reg-1|GitHub|addon-lxc|ct1|web" {
		t.Fatalf("audit = %v, want one row per use with the actor and the host-supplied slug", regs.uses)
	}

	failing := &fakeRegistries{useErr: errors.New("audit db locked")}
	view, _ = newRegistryView(t, failing, "registry.view")
	if user, pass, err := view.ResolveRegistry(asUser(t, "ops"), "ops", "envA", "reg-1", "ghcr.io/a/b", "ct1", "web"); err == nil || user != "" || pass != "" {
		t.Fatalf("an unaudited use handed out the login: %q %q %v", user, pass, err)
	}
}

// TestResolveRegistryLeavesTheVaultViewAlone: wrapping must not change what a plugin
// built against the plain view asserts, and a host without registries adds nothing.
func TestResolveRegistryLeavesTheVaultViewAlone(t *testing.T) {
	vault := &fakeVault{value: "v"}
	deps := &fakeSecretDeps{allowEnv: "envA"}
	handle := withRegistries(secretsFor(vault, deps, "addon-lxc", []string{"secrets.read"}), &fakeRegistries{})
	view, ok := handle.(pluginVault)
	if !ok {
		t.Fatal("the wrapped view no longer satisfies the vault interface")
	}
	if got, err := view.Resolve(t.Context(), "ops", "envA", "NAME", "ct1", "web", "f"); err != nil || got != "v" {
		t.Fatalf("Resolve through the wrapper: %q %v", got, err)
	}

	plain := withRegistries(secretsFor(vault, deps, "addon-lxc", []string{"secrets.read"}), nil)
	if _, ok := plain.(pluginRegistryResolver); ok {
		t.Fatal("a host without registries offered ResolveRegistry")
	}
	if withRegistries(nil, &fakeRegistries{}) != nil {
		t.Fatal("a plugin without secrets.read was handed a view through the registry wrapper")
	}
}

// asUser is a request context the way auth.Middleware leaves it: the authenticated user on it.
func asUser(t *testing.T, id string) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), auth.UserContextKey, &auth.User{ID: id})
}

func TestResolveRegistryRefusesAnEmptyUserID(t *testing.T) {
	regs := &fakeRegistries{}
	view, deps := newRegistryView(t, regs, "registry.view")
	for _, id := range []string{"", "  ", "	"} {
		_, _, err := view.ResolveRegistry(asUser(t, "ops"), id, "envA", "reg-1", "ghcr.io/acme/app", "ct1", "web")
		if secretCode(err) != "denied" {
			t.Fatalf("user %q: %v, want denied", id, err)
		}
	}
	if len(deps.asked) != 0 || regs.decrypts != 0 || len(regs.uses) != 0 {
		t.Fatalf("an empty user id reached the permission check, the decrypt or the audit: %v", deps.asked)
	}
}

// TestResolveRegistryActsOnlyForTheAuthenticatedUser: the plugin supplies userID, so the
// host holds it to the user auth.Middleware put on the request context. A plugin that
// names another user, or calls with a context carrying none, is denied.
func TestResolveRegistryActsOnlyForTheAuthenticatedUser(t *testing.T) {
	regs := &fakeRegistries{}
	view, deps := newRegistryView(t, regs, "registry.view")
	deps.grant["registry.view"] = true

	cases := map[string]context.Context{
		"another user on the context": asUser(t, "low-priv"),
		"no user on the context":      t.Context(),
	}
	for name, ctx := range cases {
		_, _, err := view.ResolveRegistry(ctx, "admin", "envA", "reg-1", "ghcr.io/acme/app", "ct1", "web")
		if secretCode(err) != "denied" {
			t.Fatalf("%s: %v, want denied", name, err)
		}
	}
	if len(deps.asked) != 0 || regs.decrypts != 0 || len(regs.uses) != 0 {
		t.Fatalf("a spoofed user reached the permission check, the decrypt or the audit: %v", deps.asked)
	}

	if _, _, err := view.ResolveRegistry(asUser(t, "admin"), "admin", "envA", "reg-1", "ghcr.io/acme/app", "ct1", "web"); err != nil {
		t.Fatalf("the authenticated user: %v", err)
	}
	if len(regs.uses) != 1 || !strings.HasPrefix(regs.uses[0], "admin|") {
		t.Fatalf("audit = %v, want the authenticated user as the actor", regs.uses)
	}
}
