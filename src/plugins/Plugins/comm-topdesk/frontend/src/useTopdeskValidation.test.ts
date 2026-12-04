// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { validateTopdesk } from './useTopdeskValidation';

const t = (key: string) => key;

const valid = {
  name: 'TOPdesk',
  instance_url: 'https://example.topdesk.net',
  login_name: 'mcharbor-api',
  application_token: 'tok',
};

describe('validateTopdesk', () => {
  it('accepts a minimal valid channel', () => {
    expect(validateTopdesk(valid, 'create', t)).toEqual({});
  });

  it('requires the token on create but not on edit', () => {
    const { application_token: _token, ...rest } = valid;
    expect(validateTopdesk(rest, 'create', t).application_token).toBe('form.required');
    expect(validateTopdesk(rest, 'edit', t).application_token).toBeUndefined();
  });

  it('refuses plain http, a bad e-mail and a non-UUID operator group', () => {
    const errors = validateTopdesk(
      { ...valid, instance_url: 'http://a.test', caller_email: 'nope', default_assignment_group: 'ops' },
      'create',
      t,
    );
    expect(errors.instance_url).toBe('form.httpsOnly');
    expect(errors.caller_email).toBe('form.badEmail');
    expect(errors.default_assignment_group).toBe('form.badUuid');
    const ok = validateTopdesk(
      { ...valid, default_assignment_group: '6a1e2d3c-0000-4000-8000-0123456789ab' },
      'create',
      t,
    );
    expect(ok.default_assignment_group).toBeUndefined();
  });

  it('keeps the reopen window and poll interval inside the backend ranges', () => {
    expect(validateTopdesk({ ...valid, reopen_window_minutes: '1441' }, 'create', t).reopen_window_minutes).toBe(
      'form.badRange',
    );
    expect(validateTopdesk({ ...valid, poll_interval_minutes: '61' }, 'create', t).poll_interval_minutes).toBe(
      'form.badRange',
    );
    expect(validateTopdesk({ ...valid, poll_interval_minutes: '0', reopen_window_minutes: '1440' }, 'create', t)).toEqual(
      {},
    );
  });

  it('checks the severity map shape the backend decodes strictly', () => {
    const bad = ['{', '[]', '{"fatal":{"impact":"x"}}', '{"critical":{"urgancy":"x"}}', '{"critical":{"impact":1}}'];
    for (const raw of bad) {
      expect(validateTopdesk({ ...valid, severity_map: raw }, 'create', t).severity_map).toBe('form.badSeverityMap');
    }
    expect(
      validateTopdesk({ ...valid, severity_map: '{"critical":{"impact":"Organisation","priority":"P1"}}' }, 'create', t)
        .severity_map,
    ).toBeUndefined();
  });
});
