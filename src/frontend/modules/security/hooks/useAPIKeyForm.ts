// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import type { PermissionSelection } from '@resources/components/security/PermissionEditor';
import type { APIKey, APIKeyGrantInput } from './useAPIKeys';

export type APIKeyFormState = {
  name: string;
  /** Days until expiry as a string option value; '' means never. Create only. */
  expiry: string;
  roleIds: string[];
  environmentIds: string[];
  selection: PermissionSelection;
  /** IP allow-list as typed: one entry per line. The server validates and canonicalises. */
  allowList: string;
  /** Refuse Bearer-only requests; turning it on mints a signing secret shown once. */
  requireSigned: boolean;
};

const EMPTY: APIKeyFormState = {
  name: '',
  expiry: '',
  roleIds: [],
  environmentIds: [],
  selection: { overrides: {}, wildcard: false },
  allowList: '',
  requireSigned: false,
};

/** Mirrors the backend's MaxAllowedCIDRs. */
export const MAX_ALLOWED_CIDRS = 32;

/** Split the typed allow-list on lines, commas and spaces, dropping blanks and repeats. */
export function parseAllowList(text: string): string[] {
  const entries = text
    .split(/[\s,]+/)
    .map((entry) => entry.trim())
    .filter((entry) => entry.length > 0);
  return [...new Set(entries)];
}

/** True when an entry matches every IPv4 or every IPv6 address, which lifts the restriction for that family. */
export function allowsEveryAddress(entries: string[]): boolean {
  return entries.some((entry) => entry === '0.0.0.0/0' || entry === '::/0');
}

/** Flatten the editor selection to explicit grant keys. Deny entries are not offered for keys. */
export function scopesFromSelection(selection: PermissionSelection): string[] {
  if (selection.wildcard) return ['*'];
  return Object.entries(selection.overrides)
    .filter(([, effect]) => effect === 'grant')
    .map(([key]) => key);
}

export function selectionFromScopes(scopes: string[]): PermissionSelection {
  if (scopes.includes('*')) return { overrides: {}, wildcard: true };
  const overrides: Record<string, 'grant' | 'deny'> = {};
  for (const key of scopes) overrides[key] = 'grant';
  return { overrides, wildcard: false };
}

function stateFromKey(key: APIKey | null): APIKeyFormState {
  if (!key) return EMPTY;
  return {
    name: key.name,
    expiry: '',
    roleIds: key.roles.map((role) => role.id),
    environmentIds: [...key.environmentIds],
    selection: selectionFromScopes(key.scopes),
    allowList: (key.allowedCidrs ?? []).join('\n'),
    requireSigned: key.requireSignedRequests ?? false,
  };
}

export function useAPIKeyForm(existing: APIKey | null, isOpen: boolean) {
  const [state, setState] = useState<APIKeyFormState>(() => stateFromKey(existing));

  // Reset whenever the dialog opens for a (different) key.
  const [seeded, setSeeded] = useState<{ isOpen: boolean; existing: APIKey | null }>({ isOpen, existing });
  if (seeded.isOpen !== isOpen || seeded.existing !== existing) {
    setSeeded({ isOpen, existing });
    if (isOpen) setState(stateFromKey(existing));
  }

  const scopes = useMemo(() => scopesFromSelection(state.selection), [state.selection]);
  const hasGrants = state.roleIds.length > 0 || scopes.length > 0;

  // Evaluated at submit: the expiry is relative to the moment of saving, and the clock cannot be read during render.
  const resolveExpiresAt = () =>
    state.expiry ? new Date(Date.now() + parseInt(state.expiry, 10) * 86_400_000).toISOString() : undefined;

  const allowedCidrs = useMemo(() => parseAllowList(state.allowList), [state.allowList]);
  const allowListTooLong = allowedCidrs.length > MAX_ALLOWED_CIDRS;
  const allowListOpen = allowsEveryAddress(allowedCidrs);

  const grants: APIKeyGrantInput = {
    roleIds: state.roleIds,
    scopes,
    environmentIds: state.environmentIds,
    allowedCidrs,
  };

  return {
    state,
    scopes,
    hasGrants,
    allowListTooLong,
    allowListOpen,
    resolveExpiresAt,
    grants,
    setName: (itemName: string) => setState((s) => ({ ...s, name: itemName })),
    setExpiry: (expiry: string) => setState((s) => ({ ...s, expiry })),
    setRoleIds: (roleIds: string[]) => setState((s) => ({ ...s, roleIds })),
    setEnvironmentIds: (environmentIds: string[]) => setState((s) => ({ ...s, environmentIds })),
    setSelection: (selection: PermissionSelection) => setState((s) => ({ ...s, selection })),
    setAllowList: (allowList: string) => setState((s) => ({ ...s, allowList })),
    setRequireSigned: (requireSigned: boolean) => setState((s) => ({ ...s, requireSigned })),
  };
}
