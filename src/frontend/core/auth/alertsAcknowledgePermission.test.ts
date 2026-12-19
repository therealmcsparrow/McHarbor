// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { ALL_PERMISSION_KEYS, PERM } from './permissionKeys';

// alerts.acknowledge is the narrow key Home Assistant and phone actions hold; the generated PERM
// must carry it next to alerts.manage, which the acknowledge route still accepts.
describe('alerts.acknowledge permission', () => {
  it('has a generated PERM constant with the exact key', () => {
    expect(PERM.ALERTS_ACKNOWLEDGE).toBe('alerts.acknowledge');
    expect(ALL_PERMISSION_KEYS).toContain('alerts.acknowledge');
  });

  it('keeps alerts.manage, which the acknowledge route still accepts', () => {
    expect(PERM.ALERTS_MANAGE).toBe('alerts.manage');
  });
});
