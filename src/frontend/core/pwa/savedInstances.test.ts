// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeEach, describe, expect, it } from 'vitest';
import { normalizeInstanceUrl, useSavedInstances } from './savedInstances';

describe('saved instances', () => {
  beforeEach(() => {
    localStorage.clear();
    useSavedInstances.setState({ instances: [] });
  });

  it('reduces input to an origin and rejects anything that is not an http address', () => {
    expect(normalizeInstanceUrl('mcharbor.lan:8705/dashboard?x=1')).toBe('https://mcharbor.lan:8705');
    expect(normalizeInstanceUrl(' http://10.0.0.5/ ')).toBe('http://10.0.0.5');
    for (const bad of ['', '   ', 'javascript:alert(1)', 'ftp://host', 'https://user:pass@host', 'not a url']) {
      expect(normalizeInstanceUrl(bad)).toBeNull();
    }
  });

  it('adds once per origin, defaults the name to the host and refuses duplicates', () => {
    const { add } = useSavedInstances.getState();
    expect(add('', 'https://a.example.com/login')).toBe('added');
    expect(add('Again', 'a.example.com')).toBe('duplicate');
    expect(add('x', 'ftp://nope')).toBe('invalid');
    expect(useSavedInstances.getState().instances).toMatchObject([
      { name: 'a.example.com', url: 'https://a.example.com' },
    ]);
  });

  it('removes an entry and stores only a name and an address in this browser', () => {
    useSavedInstances.getState().add('Lab', 'https://lab.example.com');
    const entry = useSavedInstances.getState().instances[0];
    if (!entry) throw new Error('entry was not saved');
    expect(Object.keys(entry).sort()).toEqual(['id', 'name', 'url']);
    expect(localStorage.getItem('mcharbor-saved-instances')).toContain('lab.example.com');
    useSavedInstances.getState().remove(entry.id);
    expect(useSavedInstances.getState().instances).toEqual([]);
  });
});
