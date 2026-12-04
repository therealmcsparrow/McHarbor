// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { afterEach, describe, expect, it } from 'vitest';
import { hostEnvironmentName } from './useHostEnvironment';

type Bridge = { environment?: { list?: () => { id: string; name: string; connectionType: string }[] } };
const host = window as unknown as { McharborHost?: Bridge };

describe('hostEnvironmentName', () => {
  afterEach(() => {
    delete host.McharborHost;
  });

  it('returns the display name the host bridge lists', () => {
    host.McharborHost = { environment: { list: () => [{ id: 'env-a', name: 'Homelab 01', connectionType: 'agent' }] } };
    expect(hostEnvironmentName('env-a')).toBe('Homelab 01');
  });

  it('falls back to the id when the bridge or the entry is missing', () => {
    expect(hostEnvironmentName('env-a')).toBe('env-a');
    host.McharborHost = { environment: { list: () => [] } };
    expect(hostEnvironmentName('env-a')).toBe('env-a');
  });
});
