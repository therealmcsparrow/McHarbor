// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
)

// vaultView is the host's secrets view as this plugin declares it. The host hands it
// over as `any`, and only when plugin.yaml lists secrets.read, so a later host method
// never changes what this plugin was built against.
type vaultView interface {
	Available() bool
	Resolve(ctx context.Context, userID, environmentID, name, resourceID, resourceName, field string) (string, error)
	Release(ctx context.Context, resourceID string) error
}

// Sentinel errors the handler maps onto the vault codes.
var (
	// ErrVaultUnavailable is a create that names a secret on a McHarbor that gives this
	// plugin no vault view.
	ErrVaultUnavailable = errors.New("this McHarbor gives the plugin no access to the secret vault")
	// ErrVaultDenied is a user without secrets.view where the secret is read.
	ErrVaultDenied = errors.New("the user may not read secrets in this environment")
	// ErrVaultSecretNotFound is a name no secret visible in the environment has.
	ErrVaultSecretNotFound = errors.New("no secret by that name is visible in this environment")
	// ErrVaultRevealRequired is a registry secret used by someone without
	// secrets.reveal: the value is sent to a registry the requester names, which is a
	// reveal in every way that matters, and the host's own Resolve only checks view.
	ErrVaultRevealRequired = errors.New("using a registry secret needs the secrets.reveal permission in this environment")
)

const (
	codeVaultUnavailable    = "err.ct.vault_unavailable"
	codeVaultDenied         = "err.ct.vault_denied"
	codeVaultRevealRequired = "err.ct.vault_reveal_required"
	codeVaultNotFound       = "err.ct.vault_secret_not_found"

	// permSecretsReveal is the host key a requester must hold to have a vault value
	// sent to a registry; the plugin declares it under consumes_permissions.
	permSecretsReveal = "secrets.reveal"
)

// revealChecker is the slice of the host's RBAC handle the secret gate needs.
type revealChecker interface {
	HasPermission(userID, envID, perm string) (bool, error)
}

// setReveal wires the RBAC handle that proves a requester may reveal secrets. It is
// left nil when the host gave none, and a registry secret is then refused.
func (s *Service) setReveal(checker revealChecker) {
	s.reveal = checker
}

// requireReveal refuses a registry secret unless the requester holds
// secrets.reveal in the environment. A check that cannot run is a refusal: a
// vault value must never go out on the strength of an unanswered question.
func (s *Service) requireReveal(userID, environmentID string) error {
	if s.reveal == nil {
		s.logger.Error("system containers: no rbac handle to check secrets.reveal for a registry secret")
		return ErrVaultUnavailable
	}
	allowed, err := s.reveal.HasPermission(userID, environmentID, permSecretsReveal)
	if err != nil {
		s.logger.Error("system containers: checking secrets.reveal", "error", err)
		return ErrVaultRevealRequired
	}
	if !allowed {
		return ErrVaultRevealRequired
	}
	return nil
}

// newVault narrows the host handle to vaultView, nil when the host gave none.
func newVault(handle any) vaultView {
	view, ok := handle.(vaultView)
	if !ok || view == nil || !view.Available() {
		return nil
	}
	return view
}

// setVault wires the host's secrets view after construction, so NewService's many
// callers stay unchanged.
func (s *Service) setVault(handle any) {
	s.vault = newVault(handle)
	s.registry = nil
	if s.vault != nil {
		if resolver, ok := handle.(registryResolver); ok {
			s.registry = resolver
		}
	}
}

// vaultError maps the host's coded refusal onto this plugin's sentinels.
func vaultError(err error) error {
	var coded interface{ SecretCode() string }
	if errors.As(err, &coded) {
		switch coded.SecretCode() {
		case "denied":
			return ErrVaultDenied
		case "not_found":
			return ErrVaultSecretNotFound
		case "invalid_name":
			return invalid(codeVaultNotFound, "the secret name is not a valid vault name")
		}
	}
	return fmt.Errorf("reading a secret from the vault: %w", err)
}

// releaseVault forgets the vault references a container recorded. Best effort: a stale
// reference only lingers in a secret's usage list.
func (s *Service) releaseVault(ctx context.Context, containerID string) {
	if s.vault == nil {
		return
	}
	if err := s.vault.Release(ctx, containerID); err != nil {
		s.logger.Warn("system containers: forgetting the container's vault references",
			"container", containerID, "error", err)
	}
}

// registryResolver is the host's stored-registry-login lookup as this plugin declares
// it. A host without it fails the assertion, and a registry id is then refused by name.
type registryResolver interface {
	ResolveRegistry(ctx context.Context, userID, environmentID, registryID, imageRef, resourceID, resourceName string) (string, string, error)
}

// Sentinel errors the handler maps onto the registry codes.
var (
	// ErrRegistryUnavailable is a registry id on a McHarbor whose secrets view cannot resolve one.
	ErrRegistryUnavailable = errors.New("this McHarbor cannot hand the plugin a stored registry login")
	// ErrRegistryDenied is a requester without registry.view.
	ErrRegistryDenied = errors.New("the user may not use stored registry logins")
	// ErrRegistryNotFound is a registry id with no row behind it.
	ErrRegistryNotFound = errors.New("no registry with that id exists")
	// ErrRegistryHostMismatch is a registry whose host is not the one the image is pulled from.
	ErrRegistryHostMismatch = errors.New("the registry does not serve the image's host")
)

const (
	codeRegistryUnavailable  = "err.ct.oci_registry_unavailable"
	codeRegistryDenied       = "err.ct.oci_registry_denied"
	codeRegistryNotFound     = "err.ct.oci_registry_not_found"
	codeRegistryHostMismatch = "err.ct.oci_registry_host_mismatch"
)

// registryCredential asks the host for a stored registry login as the requester. The
// host checks registry.view and the image host, and audits the use; secrets.reveal is
// not asked, because the login never reaches a person.
func (s *Service) registryCredential(ctx context.Context, userID string, ct Container, registryID, image string) (string, string, error) {
	if s.registry == nil {
		return "", "", ErrRegistryUnavailable
	}
	username, password, err := s.registry.ResolveRegistry(ctx, userID, ct.EnvironmentID, registryID, image, ct.ID, ct.Name)
	if err == nil {
		return username, password, nil
	}
	var coded interface{ SecretCode() string }
	if errors.As(err, &coded) {
		switch coded.SecretCode() {
		case "denied":
			return "", "", ErrRegistryDenied
		case "not_found":
			return "", "", ErrRegistryNotFound
		case "host_mismatch":
			return "", "", ErrRegistryHostMismatch
		}
	}
	return "", "", fmt.Errorf("resolving a stored registry login: %w", err)
}
