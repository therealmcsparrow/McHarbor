// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { apiErrorOf, assertSuccess } from '@resources/utils/api-mutation';
import { SECRET_REF_UNLINKED, withRefusedVariable } from './secretRefRefusal';

describe('withRefusedVariable', () => {
  it('puts the refused variable into the error details', () => {
    const res = withRefusedVariable(
      { success: false, code: SECRET_REF_UNLINKED, error: 'generic', data: { variable: 'DB_PASSWORD' } },
      (variable) => `variable ${variable}`,
    );
    expect(apiErrorOf(res).details.detail).toBe('variable DB_PASSWORD');
    expect(() => assertSuccess(res)).toThrow();
  });

  it('leaves every other envelope alone', () => {
    const other = { success: false, code: 'err.other', error: 'x', data: { variable: 'A' } };
    expect(withRefusedVariable(other, () => 'never')).toBe(other);
    const ok = { success: true, data: { Id: '1' } };
    expect(withRefusedVariable(ok, () => 'never')).toBe(ok);
  });
});
