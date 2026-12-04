// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { validateFreshservice } from './useFreshserviceValidation';

const t = (key: string) => key;

const valid = {
  name: 'FS',
  instance_url: 'https://acme.freshservice.com',
  api_key: 'k',
  requester_email: 'a@b.test',
};

describe('validateFreshservice', () => {
  it('accepts a minimal valid channel', () => {
    expect(validateFreshservice(valid, 'create', t)).toEqual({});
  });

  it('requires the api key on create but not on edit', () => {
    const { api_key: _key, ...rest } = valid;
    expect(validateFreshservice(rest, 'create', t).api_key).toBe('form.required');
    expect(validateFreshservice(rest, 'edit', t).api_key).toBeUndefined();
  });

  it('refuses plain http and a malformed requester', () => {
    const errors = validateFreshservice({ ...valid, instance_url: 'http://a.test', requester_email: 'nope' }, 'create', t);
    expect(errors.instance_url).toBe('form.httpsOnly');
    expect(errors.requester_email).toBe('form.badEmail');
  });

  it('mirrors the backend rules for resolve_fields', () => {
    for (const bad of ['{"status":5}', '{"tags":["x"]}', '{"id":1}']) {
      expect(validateFreshservice({ ...valid, resolve_fields: bad }, 'create', t).resolve_fields).toBe(
        'form.reservedResolveKey',
      );
    }
    expect(validateFreshservice({ ...valid, resolve_fields: '[1]' }, 'create', t).resolve_fields).toBe('form.badJson');
    expect(
      validateFreshservice({ ...valid, resolve_fields: '{"custom_fields":{"resolution_code":"x"}}' }, 'create', t)
        .resolve_fields,
    ).toBeUndefined();
  });

  it('needs a valid field name only in custom_field mode', () => {
    expect(validateFreshservice({ ...valid, correlation_mode: 'tag' }, 'create', t).correlation_field).toBeUndefined();
    expect(
      validateFreshservice({ ...valid, correlation_mode: 'custom_field', correlation_field: 'Bad-Name' }, 'create', t)
        .correlation_field,
    ).toBe('form.badFieldName');
    expect(
      validateFreshservice({ ...valid, correlation_mode: 'custom_field', correlation_field: 'mcharbor_key' }, 'create', t)
        .correlation_field,
    ).toBeUndefined();
  });

  it('checks the status id lists and the group id', () => {
    const errors = validateFreshservice({ ...valid, ack_status_ids: '6,x', default_assignment_group: 'ops' }, 'create', t);
    expect(errors.ack_status_ids).toBe('form.badIdList');
    expect(errors.default_assignment_group).toBe('form.badNumber');
    expect(validateFreshservice({ ...valid, ack_status_ids: '6, 7' }, 'create', t).ack_status_ids).toBeUndefined();
  });
});
