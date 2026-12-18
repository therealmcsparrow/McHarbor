// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// errVaultUnavailable means the service was built without encryption, so it has
// no vault to check or resolve a config link with.
var errVaultUnavailable = errors.New("identity: no secrets vault configured")

func configOwner(id, name string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: providersTable, RowID: id, RowName: name}
}

// configLinkKeys lists the plugin config fields a link may fill: the ones the
// adapter's schema declares secret, minus client_secret, whose link lives in its
// own column and is owned by the client-secret logic.
func (s *Service) configLinkKeys(providerType string) []string {
	keys := make([]string, 0, 4)
	for k := range s.configSecretKeys(providerType) {
		if k != fieldClientSecret {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// configLinkRequest validates and normalises the link fields of a request. A
// reserved or client_secret field is refused as not linkable, never ignored.
func configLinkRequest(links map[string]string, unlinks []string) (secrets.ConfigLinkRequest, error) {
	req := secrets.ConfigLinkRequest{}
	check := func(field string) error {
		if strings.HasPrefix(field, "_") || field == fieldClientSecret {
			return fmt.Errorf("%w: field %q cannot take a config link", secrets.ErrNotLinkable, field)
		}
		return nil
	}
	if len(links) > 0 {
		req.Link = make(map[string]string, len(links))
		for k, v := range links {
			field := strings.TrimSpace(k)
			if err := check(field); err != nil {
				return req, err
			}
			req.Link[field] = strings.TrimSpace(v)
		}
	}
	for _, f := range unlinks {
		field := strings.TrimSpace(f)
		if err := check(field); err != nil {
			return req, err
		}
		req.Unlink = append(req.Unlink, field)
	}
	return req, nil
}

// checkReservedConfig refuses a request config that carries the reserved links
// key: links come only from configLinks, never from the config map itself.
func checkReservedConfig(cfg map[string]string) error {
	if _, has := cfg[secrets.ConfigLinksKey]; has {
		return fmt.Errorf("%w: %s is reserved", secrets.ErrNotLinkable, secrets.ConfigLinksKey)
	}
	return nil
}

// applyConfigLinks turns the config a save would write into the one it stores.
// merged and stored are in stored form (secrets still encrypted); the check
// compares decrypted values so an unchanged legacy `${secret:NAME}` is not
// reconverted, and an unchanged secret keeps its stored ciphertext byte for byte.
func (s *Service) applyConfigLinks(
	ctx context.Context, userID string, owner secrets.LinkTarget, providerType string,
	merged, stored map[string]string, req secrets.ConfigLinkRequest,
) (map[string]string, error) {
	if s.vault == nil {
		if len(req.Link) > 0 || len(req.Unlink) > 0 {
			return nil, fmt.Errorf("%w: the vault is unavailable", secrets.ErrLinkScopeDenied)
		}
		return merged, nil
	}
	storedPlain, err := s.decryptConfigValues(stored)
	if err != nil {
		return nil, err
	}
	mergedPlain, err := s.decryptConfigValues(merged)
	if err != nil {
		return nil, err
	}
	out, err := s.vault.ApplyConfigLinksWith(ctx, userID, owner, s.configLinkKeys(providerType), mergedPlain, storedPlain, req)
	if err != nil {
		return nil, fmt.Errorf("linking config of provider %q: %w", owner.RowName, err)
	}
	for k, v := range out {
		if sv, ok := stored[k]; ok && encryption.IsEncrypted(sv) && storedPlain[k] == v {
			out[k] = sv
		} else if mv, ok := merged[k]; ok && encryption.IsEncrypted(mv) && mergedPlain[k] == v {
			// Back to its sealed form: left as plaintext, a value that itself looks sealed (a pasted
			// ciphertext) would be stored verbatim and later opened as the value it seals.
			out[k] = mv
		}
	}
	return out, nil
}

// resolveConfigLinks fills each linked field of a decrypted config with its
// secret's current value and drops the reserved key, so a plugin never sees it.
// A config with no links passes through; one with links and no vault fails closed.
func (s *Service) resolveConfigLinks(ctx context.Context, provider runtimeProvider, cfg map[string]string) (map[string]string, error) {
	if _, linked := cfg[secrets.ConfigLinksKey]; !linked {
		return cfg, nil
	}
	if s.vault == nil {
		return nil, errVaultUnavailable
	}
	resolved, err := s.vault.ResolveConfigLinks(ctx, configOwner(provider.ID, provider.Name), cfg)
	if err != nil {
		return nil, fmt.Errorf("resolving vault links of provider %q: %w", provider.Name, err)
	}
	return resolved, nil
}

// syncConfigLinks brings the link reference rows of one provider in line with a
// save, on the caller's transaction, and reports what changed for the audit.
func (s *Service) syncConfigLinks(
	ctx context.Context, tx secrets.ConfigLinkDB, owner secrets.LinkTarget, before, after map[string]string,
) ([]secrets.ConfigLinkChange, error) {
	if s.vault == nil {
		return nil, nil
	}
	changes, err := s.vault.SyncConfigLinkReferences(ctx, tx, owner, before, after)
	if err != nil {
		return nil, fmt.Errorf("recording config links of provider %s: %w", owner.RowID, err)
	}
	return changes, nil
}

// dropConfigLinkReferences removes the link reference rows of a provider about
// to be deleted, so the secrets it linked can be deleted afterwards.
func (s *Service) dropConfigLinkReferences(ctx context.Context, id string) error {
	if s.vault == nil {
		return nil
	}
	stored, err := s.storedConfig(ctx, id)
	if err != nil {
		return err
	}
	return s.dropReferencesOf(ctx, id, stored)
}

// dropReferencesOf removes the link references the config cfg records for
// provider id; Create uses it to undo a row whose client-secret link failed.
func (s *Service) dropReferencesOf(ctx context.Context, id string, cfg map[string]string) error {
	if s.vault == nil {
		return nil
	}
	links, err := secrets.ConfigLinksOf(cfg)
	if err != nil {
		return fmt.Errorf("reading config links before delete: %w", err)
	}
	for field, secretID := range links {
		if err := s.vault.DeleteReference(ctx, secretID, resourceLinkPrefix+providersTable, id, field); err != nil {
			return fmt.Errorf("dropping the %s link reference: %w", field, err)
		}
	}
	return nil
}
