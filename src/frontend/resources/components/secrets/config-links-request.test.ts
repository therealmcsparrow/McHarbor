// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { configLinksRequest, configWithoutLinkEdits } from './config-links-request';
import { schemaSecretDecls } from './schema-secret-fields';

describe('configLinksRequest', () => {
  it('maps a pick to configLinks and an unlink to configUnlinks', () => {
    expect(configLinksRequest({ a: { secretId: 's1' }, b: { unlink: true } })).toEqual({
      configLinks: { a: 's1' },
      configUnlinks: ['b'],
    });
  });

  it('omits untouched and empty edits', () => {
    expect(configLinksRequest({ a: undefined, b: { value: '' }, c: { value: 'typed' } })).toEqual({});
  });
});

describe('configWithoutLinkEdits', () => {
  it('drops linked and unlinked fields, keeps the rest', () => {
    const config = { a: '1', b: '2', c: '3' };
    expect(configWithoutLinkEdits(config, { configLinks: { a: 's1' }, configUnlinks: ['b'] })).toEqual({ c: '3' });
  });
});

describe('schemaSecretDecls', () => {
  const schema = [
    { key: 'client_secret', label: 'Client secret', type: 'secret' },
    { key: 'token', type: 'string', secret: true },
    { key: 'host', label: 'Host', type: 'string' },
  ];

  it('lists secret fields under their exact key with a label fallback', () => {
    expect(schemaSecretDecls(schema)).toEqual([
      { key: 'client_secret', label: 'Client secret' },
      { key: 'token', label: 'token' },
    ]);
  });

  it('skips excluded column fields regardless of casing', () => {
    expect(schemaSecretDecls(schema, ['clientSecret'])).toEqual([{ key: 'token', label: 'token' }]);
  });
});
