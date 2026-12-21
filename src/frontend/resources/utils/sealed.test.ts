// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { ApiError } from '@resources/utils/api-mutation';
import { isSudoRequired, sealedOwnerOf, sealedOwnersOf } from './sealed';

describe('sealed volume helpers', () => {
  it('reads the owner out of a sealed volume name and nothing out of any other', () => {
    expect(sealedOwnerOf('mcharbor-secrets-d1abc')).toBe('d1abc');
    expect(sealedOwnerOf('mcharbor-secrets-')).toBeNull();
    expect(sealedOwnerOf('pgdata')).toBeNull();
  });

  it('lists each owner once, from volume mounts only', () => {
    expect(
      sealedOwnersOf([
        { Type: 'volume', Name: 'mcharbor-secrets-a1' },
        { Type: 'volume', Name: 'mcharbor-secrets-a1' },
        { Type: 'bind', Name: 'mcharbor-secrets-b2' },
        { Type: 'volume', Name: 'data' },
      ]),
    ).toEqual(['a1']);
  });

  it('recognises the sudo-required refusal by its code, not its text', () => {
    expect(isSudoRequired(new ApiError('Confirm', 403, { summary: 'Confirm', code: 'err.auth.sudo_required' }))).toBe(
      true,
    );
    expect(isSudoRequired(new ApiError('Confirm', 403, { summary: 'Confirm', code: 'err.rbac.denied' }))).toBe(false);
    expect(isSudoRequired(null)).toBe(false);
  });
});
