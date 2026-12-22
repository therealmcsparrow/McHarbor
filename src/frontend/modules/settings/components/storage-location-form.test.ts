// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { pluginFormPatch } from './storage-location-form';

describe('pluginFormPatch', () => {
  it('sends the port a plugin form typed as a number, because the API refuses text', () => {
    expect(pluginFormPatch({ port: '2222' }).port).toBe(2222);
    expect(pluginFormPatch({ port: '22a' }).port).toBe(22);
  });

  it('leaves the port out when the field is emptied', () => {
    expect(pluginFormPatch({ port: '' }).port).toBeUndefined();
  });

  it('keeps plugin-only keys in config and host keys on the form', () => {
    const patch = pluginFormPatch({ server: 'nas.local', auth_method: 'domain', domain: 'CORP' });
    expect(patch.config).toEqual({ server: 'nas.local', auth_method: 'domain' });
    expect(patch.domain).toBe('CORP');
  });
});
