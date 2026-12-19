// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { changeItem, chooseService, containerRef } from './statusItemDraft';
import type { StatusPageItemInput } from './useStatusPages';

const item: StatusPageItemInput = { kind: 'container', environmentId: 'env-1', ref: 'web-1', displayName: 'Website' };

describe('changeItem', () => {
  it('clears the reference when the environment changes', () => {
    expect(changeItem(item, { environmentId: 'env-2' }).ref).toBe('');
  });

  it('clears the reference when the kind changes', () => {
    expect(changeItem(item, { kind: 'stack' }).ref).toBe('');
  });

  it('keeps the reference when something else changes or the same value is set again', () => {
    expect(changeItem(item, { displayName: 'Shop' }).ref).toBe('web-1');
    expect(changeItem(item, { kind: 'container', environmentId: 'env-1' }).ref).toBe('web-1');
  });
});

describe('chooseService', () => {
  it('pre-fills the public name from the service only while it is empty', () => {
    const blank = { ...item, displayName: ' ' };
    expect(chooseService(blank, { value: 'db', label: 'Database' })).toMatchObject({
      ref: 'db',
      displayName: 'Database',
    });
    expect(chooseService(item, { value: 'db', label: 'Database' })).toMatchObject({
      ref: 'db',
      displayName: 'Website',
    });
  });
});

describe('containerRef', () => {
  it('drops the slash Docker puts before a name', () => {
    expect(containerRef(['/web-1', '/alias'])).toBe('web-1');
    expect(containerRef(undefined)).toBe('');
  });
});
