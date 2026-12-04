// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { FIELDS, isVisible } from './fields';
import { validateServiceNow } from './useServiceNowValidation';

const t = (key: string) => key;

const valid = { name: 'SN', instance_url: 'https://acme.service-now.com', username: 'u', password: 'p' };

describe('validateServiceNow', () => {
  it('accepts a minimal basic-auth channel and an OAuth one', () => {
    expect(validateServiceNow(valid, 'create', t)).toEqual({});
    const oauth = { name: 'SN', instance_url: 'https://a.service-now.com', auth_type: 'oauth', client_id: 'c', client_secret: 's' };
    expect(validateServiceNow(oauth, 'create', t)).toEqual({});
  });

  it('asks only for the credential pair of the chosen auth type', () => {
    const errors = validateServiceNow({ name: 'SN', instance_url: 'https://a.service-now.com', auth_type: 'oauth' }, 'create', t);
    expect(Object.keys(errors).sort()).toEqual(['client_id', 'client_secret']);
  });

  it('lets an edit keep a stored secret', () => {
    const { password: _p, ...rest } = valid;
    expect(validateServiceNow(rest, 'create', t).password).toBe('form.required');
    expect(validateServiceNow(rest, 'edit', t).password).toBeUndefined();
  });

  it('mirrors the instance_url rules of the backend', () => {
    expect(validateServiceNow({ ...valid, instance_url: 'http://a.service-now.com' }, 'create', t).instance_url).toBe('form.httpsOnly');
    for (const bad of ['https://a.service-now.com/api', 'https://u:p@a.service-now.com', 'https://a.service-now.com?x=1']) {
      expect(validateServiceNow({ ...valid, instance_url: bad }, 'create', t).instance_url).toBe('form.hostOnly');
    }
    expect(validateServiceNow({ ...valid, instance_url: 'https://a.service-now.com/' }, 'create', t).instance_url).toBeUndefined();
  });

  it('bounds the minute fields and refuses a ^ in the close code', () => {
    expect(validateServiceNow({ ...valid, reopen_window_minutes: '1441' }, 'create', t).reopen_window_minutes).toBe('form.badNumber');
    expect(validateServiceNow({ ...valid, poll_interval_minutes: '61' }, 'create', t).poll_interval_minutes).toBe('form.badNumber');
    expect(validateServiceNow({ ...valid, poll_interval_minutes: '60' }, 'create', t).poll_interval_minutes).toBeUndefined();
    expect(validateServiceNow({ ...valid, close_code: 'x^ORy' }, 'create', t).close_code).toBe('form.badCloseCode');
  });

  it('checks the severity map shape', () => {
    expect(validateServiceNow({ ...valid, severity_map: '[1]' }, 'create', t).severity_map).toBe('form.badJson');
    for (const bad of ['{"fatal":{"impact":"1"}}', '{"critical":{"impact":"9"}}', '{"critical":{"severity":"0"}}', '{"critical":1}']) {
      expect(validateServiceNow({ ...valid, severity_map: bad }, 'create', t).severity_map).toBe('form.badSeverityMap');
    }
    expect(validateServiceNow({ ...valid, severity_map: '{"critical":{"impact":"1","urgency":"2"}}' }, 'create', t).severity_map).toBeUndefined();
  });

  it('does not validate fields hidden by the mode', () => {
    const event = { ...valid, mode: 'event', reopen_window_minutes: '9999', close_code: 'x^y' };
    expect(validateServiceNow(event, 'create', t)).toEqual({});
  });
});

describe('isVisible', () => {
  const field = (key: string) => FIELDS.find((f) => f.key === key)!;
  it('applies the defaults until the operator changes a select', () => {
    expect(isVisible(field('caller_id'), {})).toBe(true);
    expect(isVisible(field('event_source'), {})).toBe(false);
    expect(isVisible(field('username'), {})).toBe(true);
    expect(isVisible(field('client_id'), {})).toBe(false);
    expect(isVisible(field('event_source'), { mode: 'event' })).toBe(true);
    expect(isVisible(field('caller_id'), { mode: 'event' })).toBe(false);
    expect(isVisible(field('client_id'), { auth_type: 'oauth' })).toBe(true);
  });
});
