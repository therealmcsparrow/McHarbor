// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { SecretPolicyPrincipal, SecretPolicySpec, SecretRevealMode } from './types';

export const REVEAL_MODES: SecretRevealMode[] = ['default', 'never', 'two_person'];

export const DEFAULT_POLICY: SecretPolicySpec = {
  revealMode: 'default',
  revealApprovers: 1,
  revealPrincipals: null,
  usePrincipals: null,
  onExpiry: 'warn',
};

/** Principals as MultiSelect values ("role:<id>", "user:<id>"). */
export function principalValues(list: SecretPolicyPrincipal[] | null | undefined): string[] {
  return (list ?? []).map((p) => `${p.type}:${p.id}`);
}

/** MultiSelect values back to principals; nothing selected means the policy does not narrow. */
export function valuesToPrincipals(values: string[]): SecretPolicyPrincipal[] | null {
  const out: SecretPolicyPrincipal[] = [];
  for (const value of values) {
    const [type, ...rest] = value.split(':');
    const id = rest.join(':');
    if ((type === 'role' || type === 'user') && id) out.push({ type, id });
  }
  return out.length > 0 ? out : null;
}

const RANK: Record<SecretRevealMode, number> = { default: 0, two_person: 1, never: 2 };

function widens(prev: SecretPolicyPrincipal[] | null, next: SecretPolicyPrincipal[] | null): boolean {
  if (!prev) return false;
  if (!next) return true;
  const had = new Set(principalValues(prev));
  return principalValues(next).some((v) => !had.has(v));
}

export function isProtected(spec: SecretPolicySpec): boolean {
  return spec.revealMode === 'two_person' || spec.revealMode === 'never';
}

/**
 * Mirrors core/secrets Loosens: whether next lets anyone do anything prev did not. Loosening a
 * protected policy is held for a second person, so the form says so before saving.
 */
export function loosens(prev: SecretPolicySpec, next: SecretPolicySpec): boolean {
  if (RANK[next.revealMode] < RANK[prev.revealMode]) return true;
  if (
    prev.revealMode === 'two_person' &&
    next.revealMode === 'two_person' &&
    next.revealApprovers < prev.revealApprovers
  )
    return true;
  if (widens(prev.revealPrincipals, next.revealPrincipals) || widens(prev.usePrincipals, next.usePrincipals))
    return true;
  return prev.onExpiry === 'block' && next.onExpiry === 'warn';
}

/** Whether saving next needs a second person's approval. */
export function needsSecondPerson(prev: SecretPolicySpec, next: SecretPolicySpec): boolean {
  return isProtected(prev) && loosens(prev, next);
}
