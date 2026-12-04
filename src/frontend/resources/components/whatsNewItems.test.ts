// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { getReleaseItems } from './whatsNewItems';

describe('getReleaseItems', () => {
  it('gives the release candidate the highlights of the release it previews', () => {
    const release = getReleaseItems('2026.12.01');
    expect(release.length).toBeGreaterThan(0);
    expect(getReleaseItems('2026.12.01-rc.1')).toEqual(release);
  });

  it('returns nothing for a version without a branch', () => {
    expect(getReleaseItems('2026.12.01-rc.2')).toEqual([]);
  });
});
