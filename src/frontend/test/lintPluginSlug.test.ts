// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.
import { describe, expect, it } from 'vitest';
import { pluginSlugPattern, pluginSlugs } from '../lint/config';

describe('host plugin-slug lint pattern', () => {
  const slugs = pluginSlugs();
  const pattern = pluginSlugPattern(slugs);

  it('reads the real slug list from src/plugins/Plugins', () => {
    expect(slugs.length).toBeGreaterThan(50);
    expect(slugs).toContain('addon-kvm');
    expect(slugs).toContain('storage-sftp');
  });

  it('flags every real plugin slug', () => {
    for (const slug of slugs) expect(pattern.test(slug), slug).toBe(true);
  });

  it('lets the built-in widget ids that only look like slugs through', () => {
    for (const id of ['storage-breakdown', 'snapshot-status', 'storage-select', 'addon', 'scanner-select']) {
      expect(slugs).not.toContain(id);
      expect(pattern.test(id), id).toBe(false);
    }
  });

  it('does not match a substring or a longer id', () => {
    expect(pattern.test('addon-kvm-extra')).toBe(false);
    expect(pattern.test('my-addon-kvm')).toBe(false);
  });
});
