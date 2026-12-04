// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { locationInputOf } from './EnvironmentLocationFields';

const draft = (latitude: string, longitude: string, label = '') => ({ latitude, longitude, label });

describe('locationInputOf', () => {
  it('accepts in-range coordinates, trimming the label, and clears when both are empty', () => {
    expect(locationInputOf(draft('52.37', '4.9', ' Amsterdam '))).toEqual({
      latitude: 52.37,
      longitude: 4.9,
      label: 'Amsterdam',
    });
    expect(locationInputOf(draft('', '', 'ignored'))).toEqual({ latitude: null, longitude: null, label: '' });
  });

  it('refuses out-of-range, non-numeric and half-filled coordinates', () => {
    expect(locationInputOf(draft('90.5', '0'))).toBeNull();
    expect(locationInputOf(draft('0', '-180.1'))).toBeNull();
    expect(locationInputOf(draft('abc', '0'))).toBeNull();
    expect(locationInputOf(draft('10', ''))).toBeNull();
  });
});
