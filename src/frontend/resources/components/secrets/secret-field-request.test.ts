// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { secretEditsRequest, secretFieldRequest, trimmedEdit } from './secret-field-request';

describe('secretFieldRequest', () => {
  it('omits an untouched field', () => {
    expect(secretFieldRequest('password', undefined)).toEqual({});
  });

  it('omits an emptied value so it cannot blank a credential', () => {
    expect(secretFieldRequest('password', { value: '' })).toEqual({});
  });

  it('maps a typed value to the field itself', () => {
    expect(secretFieldRequest('apiKey', { value: 'k' })).toEqual({ apiKey: 'k' });
  });

  it('maps a chosen secret to <field>SecretId only', () => {
    expect(secretFieldRequest('apiKey', { secretId: 's1' })).toEqual({ apiKeySecretId: 's1' });
  });

  it('maps an unlink to <field>Unlink', () => {
    expect(secretFieldRequest('apiKey', { unlink: true })).toEqual({ apiKeyUnlink: true });
  });

  it('merges several fields', () => {
    expect(
      secretEditsRequest({ password: { value: 'p' }, privateKey: { secretId: 's2' }, passphrase: undefined }),
    ).toEqual({ password: 'p', privateKeySecretId: 's2' });
  });
});

describe('trimmedEdit', () => {
  it('trims a typed value and leaves a link or unlink alone', () => {
    expect(trimmedEdit({ value: '  k  ' })).toEqual({ value: 'k' });
    expect(trimmedEdit({ secretId: 's1' })).toEqual({ secretId: 's1' });
    expect(trimmedEdit({ unlink: true })).toEqual({ unlink: true });
    expect(trimmedEdit(undefined)).toBeUndefined();
  });

  it('turns a whitespace-only value into nothing to send', () => {
    expect(secretFieldRequest('apiKey', trimmedEdit({ value: '   ' }))).toEqual({});
  });

  it('keeps a reference intact so the server can still refuse it', () => {
    expect(secretFieldRequest('apiKey', trimmedEdit({ value: ' ${secret:K} ' }))).toEqual({ apiKey: '${secret:K}' });
  });
});
