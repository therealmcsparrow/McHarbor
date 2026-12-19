// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { DEFAULT_POLICY, loosens, needsSecondPerson, principalValues, valuesToPrincipals } from './policyForm';
import type { SecretPolicySpec } from './types';

const twoPerson: SecretPolicySpec = {
  revealMode: 'two_person',
  revealApprovers: 2,
  revealPrincipals: null,
  usePrincipals: [{ type: 'role', id: 'ops' }],
  onExpiry: 'block',
};

describe('secret policy form', () => {
  it('treats every widening of a protected policy as a loosening, and nothing else', () => {
    expect(loosens(twoPerson, twoPerson)).toBe(false);
    expect(loosens(twoPerson, { ...twoPerson, revealMode: 'never' })).toBe(false);
    expect(loosens(twoPerson, { ...twoPerson, revealApprovers: 3 })).toBe(false);
    expect(loosens(twoPerson, { ...twoPerson, revealMode: 'default' })).toBe(true);
    expect(loosens(twoPerson, { ...twoPerson, revealApprovers: 1 })).toBe(true);
    expect(loosens(twoPerson, { ...twoPerson, usePrincipals: null })).toBe(true);
    expect(
      loosens(twoPerson, {
        ...twoPerson,
        usePrincipals: [...(twoPerson.usePrincipals ?? []), { type: 'user', id: 'u' }],
      }),
    ).toBe(true);
    expect(loosens(twoPerson, { ...twoPerson, onExpiry: 'warn' })).toBe(true);
  });

  it('holds a loosening only when the policy in force is protected', () => {
    expect(needsSecondPerson(twoPerson, { ...twoPerson, revealMode: 'default' })).toBe(true);
    expect(needsSecondPerson({ ...DEFAULT_POLICY, onExpiry: 'block' }, DEFAULT_POLICY)).toBe(false);
  });

  it('round-trips principals and reads an empty selection as no narrowing', () => {
    const values = principalValues(twoPerson.usePrincipals);
    expect(values).toEqual(['role:ops']);
    expect(valuesToPrincipals(values)).toEqual(twoPerson.usePrincipals);
    expect(valuesToPrincipals([])).toBeNull();
    expect(valuesToPrincipals(['group:x', 'user:'])).toBeNull();
  });
});
