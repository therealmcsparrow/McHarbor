// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { validateOpenText } from './useOpenTextValidation';

const t = (key: string) => key;

const valid = {
  name: 'SM',
  instance_url: 'https://smax.example.com',
  tenant_id: '100000002',
  username: 'mch',
  password: 'pw',
  external_system: 'McHarbor',
  service_id: '11639',
  completion_code: 'NoFaultFound',
};

describe('validateOpenText', () => {
  it('accepts a minimal valid channel', () => {
    expect(validateOpenText(valid, 'create', t)).toEqual({});
  });

  it('requires the password on create but not on edit', () => {
    const { password: _pw, ...rest } = valid;
    expect(validateOpenText(rest, 'create', t).password).toBe('form.required');
    expect(validateOpenText(rest, 'edit', t).password).toBeUndefined();
  });

  it('refuses plain http and a path on the instance URL', () => {
    expect(validateOpenText({ ...valid, instance_url: 'http://a.test' }, 'create', t).instance_url).toBe('form.httpsOnly');
    expect(validateOpenText({ ...valid, instance_url: 'https://a.test/saw' }, 'create', t).instance_url).toBe('form.bareHost');
    expect(validateOpenText({ ...valid, instance_url: 'https://u:p@a.test' }, 'create', t).instance_url).toBe('form.bareHost');
  });

  it('wants digits for the tenant, service and group ids', () => {
    const errors = validateOpenText({ ...valid, tenant_id: '10a', service_id: 'svc', default_assignment_group: 'ops' }, 'create', t);
    expect(errors.tenant_id).toBe('form.digitsOnly');
    expect(errors.service_id).toBe('form.digitsOnly');
    expect(errors.default_assignment_group).toBe('form.digitsOnly');
  });

  it('checks the resolve phase and the lookback range', () => {
    expect(validateOpenText({ ...valid, resolve_phase: 'Done' }, 'create', t).resolve_phase).toBe('form.badPhase');
    expect(validateOpenText({ ...valid, resolve_phase: 'close' }, 'create', t).resolve_phase).toBeUndefined();
    expect(validateOpenText({ ...valid, dedup_lookback_hours: '169' }, 'create', t).dedup_lookback_hours).toBe('form.badLookback');
  });

  it('mirrors the backend rules for severity_map', () => {
    expect(validateOpenText({ ...valid, severity_map: 'nope' }, 'create', t).severity_map).toBe('form.badJson');
    expect(
      validateOpenText({ ...valid, severity_map: '{"critical":{"ImpactScope":"Huge","Urgency":"NoDisruption"}}' }, 'create', t).severity_map,
    ).toBe('form.badSeverityMap');
    expect(
      validateOpenText({ ...valid, severity_map: '{"critical":{"ImpactScope":"Enterprise","Urgency":"TotalLossOfService"}}' }, 'create', t)
        .severity_map,
    ).toBeUndefined();
  });
});
