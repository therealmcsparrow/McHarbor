// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { declaredSecretFields } from './schema-secret-fields';

const candidates = ['password', 'privateKey', 'accessKeyId', 'secretAccessKey', 'clientSecret'] as const;

describe('declaredSecretFields', () => {
  it('matches snake_case schema keys to camelCase columns', () => {
    const schema = [
      { key: 'access_key_id', type: 'secret' },
      { key: 'secret_access_key', type: 'password' },
      { key: 'private_key', type: 'string', secret: true },
    ];

    expect(declaredSecretFields(schema, candidates)).toEqual(['privateKey', 'accessKeyId', 'secretAccessKey']);
  });

  it('ignores fields that are not secret', () => {
    expect(
      declaredSecretFields(
        [
          { key: 'password', type: 'string' },
          { key: 'host', type: 'secret' },
        ],
        candidates,
      ),
    ).toEqual([]);
  });

  it('is null when the schema is unknown so the caller can fall back', () => {
    expect(declaredSecretFields(undefined, candidates)).toBeNull();
    expect(declaredSecretFields([], candidates)).toBeNull();
  });
});
