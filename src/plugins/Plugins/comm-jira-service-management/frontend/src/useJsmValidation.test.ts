// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { validateJsm } from './useJsmValidation';

const t = (key: string) => key;
const base = {
  name: 'JSM',
  instance_url: 'https://acme.atlassian.net',
  deployment: 'cloud',
  email: 'bot@acme.test',
  api_token: 'x',
  service_desk_id: '3',
  request_type_id: '17',
  project_key: 'OPS',
};

describe('validateJsm', () => {
  it('accepts a complete Cloud request-mode config', () => {
    expect(validateJsm(base, 'create', t)).toEqual({});
  });

  it('refuses plain http because the token travels in a header', () => {
    expect(validateJsm({ ...base, instance_url: 'http://acme.atlassian.net' }, 'create', t).instance_url).toBe('form.httpsOnly');
  });

  it('needs the email only on Cloud', () => {
    expect(validateJsm({ ...base, email: '' }, 'create', t).email).toBe('form.required');
    expect(validateJsm({ ...base, deployment: 'datacenter', email: '' }, 'create', t).email).toBeUndefined();
  });

  it('keeps the saved token when editing', () => {
    expect(validateJsm({ ...base, api_token: '' }, 'edit', t).api_token).toBeUndefined();
    expect(validateJsm({ ...base, api_token: '' }, 'create', t).api_token).toBe('form.required');
  });

  it('refuses alerts mode on Data Center', () => {
    expect(validateJsm({ ...base, deployment: 'datacenter', mode: 'alerts' }, 'create', t).mode).toBe('form.alertsCloudOnly');
  });

  it('does not require service desk fields in alerts mode', () => {
    const errors = validateJsm({ ...base, mode: 'alerts', service_desk_id: '', request_type_id: '', project_key: '' }, 'create', t);
    expect(errors).toEqual({});
  });

  it('rejects a severity map that is not a JSON object', () => {
    expect(validateJsm({ ...base, severity_map: '[1]' }, 'create', t).severity_map).toBe('form.badJson');
    expect(validateJsm({ ...base, severity_map: '{"critical":{"alert":"P2"}}' }, 'create', t).severity_map).toBeUndefined();
  });
});
