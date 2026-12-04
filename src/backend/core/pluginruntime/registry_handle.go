// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"fmt"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/registrytags"
)

// RegistrySource is the host's stored registry logins as a plugin's secrets view uses
// them. The registry module implements it, so core names no registry key or table.
type RegistrySource interface {
	// ViewPermission is the key the acting user must hold to have a stored login used.
	ViewPermission() string
	// RegistryByID reads a row's URL and name without decrypting anything.
	RegistryByID(ctx context.Context, id string) (url, name string, found bool, err error)
	// CredentialsByID decrypts the row's login; it is called only after every check passed.
	CredentialsByID(ctx context.Context, id string) (username, password string, err error)
	// RecordCredentialUse writes the audit row for one use; a failure withholds the login.
	RecordCredentialUse(ctx context.Context, userID, environmentID, registryID, registryName, pluginSlug, resourceID, resourceName string) error
}

// pluginSecretsRegistry is a secrets view that can also resolve a stored registry
// login. It embeds the plain view, so a plugin built against that still asserts it.
type pluginSecretsRegistry struct {
	*pluginSecrets
	registries RegistrySource
}

// withRegistries adds ResolveRegistry to a secrets view, and returns view unchanged
// when the plugin has no view or the host has no registries.
func withRegistries(view any, registries RegistrySource) any {
	base, ok := view.(*pluginSecrets)
	if !ok || base == nil || registries == nil {
		return view
	}
	return &pluginSecretsRegistry{pluginSecrets: base, registries: registries}
}

// ResolveRegistry returns the stored login of registryID for pulling imageRef on userID's behalf.
//
// The user, not the plugin, must hold the registry view key (and must be the request's own
// authenticated user), and the row must name the
// host imageRef is pulled from, so a plugin cannot aim a stored login at a registry of
// its choosing. Every check runs before the decrypt, and every use is audited.
func (p *pluginSecretsRegistry) ResolveRegistry(ctx context.Context, userID, environmentID, registryID, imageRef, resourceID, resourceName string) (string, string, error) {
	if strings.TrimSpace(userID) == "" {
		return "", "", &SecretError{Code: "denied"}
	}
	// userID comes from the plugin, so it is held to the user auth.Middleware put on the request
	// context; a plugin cannot borrow another user's registry.view or audit row.
	if caller := auth.UserFromContext(ctx); caller == nil || caller.ID != userID {
		return "", "", &SecretError{Code: "denied"}
	}
	ok, err := p.perms.HasPermissionInContext(ctx, userID, environmentID, p.registries.ViewPermission())
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", &SecretError{Code: "denied"}
	}

	registryID = strings.TrimSpace(registryID)
	if registryID == "" {
		return "", "", &SecretError{Code: "not_found"}
	}
	url, name, found, err := p.registries.RegistryByID(ctx, registryID)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", &SecretError{Code: "not_found"}
	}
	want := imageHost(imageRef)
	if want == "" || registrytags.HostKey(url) != want {
		return "", "", &SecretError{Code: "host_mismatch"}
	}

	username, password, err := p.registries.CredentialsByID(ctx, registryID)
	if err != nil {
		return "", "", err
	}
	if err := p.registries.RecordCredentialUse(ctx, userID, environmentID, registryID, name, p.slug, resourceID, resourceName); err != nil {
		return "", "", fmt.Errorf("recording the registry login use: %w", err)
	}
	return username, password, nil
}

// imageHost is the registry host an image reference is pulled from, normalised the
// way registrytags.HostKey normalises a stored URL, or "" when it cannot be read.
func imageHost(ref string) string {
	ref = strings.TrimSpace(ref)
	if at := strings.Index(ref, "@"); at >= 0 {
		ref = ref[:at]
	}
	if slash := strings.LastIndex(ref, "/"); strings.Contains(ref[slash+1:], ":") {
		ref = ref[:strings.LastIndex(ref, ":")]
	}
	repo, err := registrytags.ParseRepository(ref)
	if err != nil {
		return ""
	}
	return registrytags.HostKey(repo.Host)
}
