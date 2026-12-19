// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import type { Secret } from './types';
import { dueCounts, dueState, inFolder, lifecycleChanges, matchesDue, parseTags, draftFromSecret } from './lifecycle';
import { folderPathValid, isRestrictedPath, normalizeFolderPath } from './folderPath';
import { grantRows, rowsToGrants, toggleAction } from './folderGrants';

const base: Secret = {
  id: 's',
  name: 'S',
  kind: 'env',
  scope: 'global',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

const now = new Date('2026-06-01T12:00:00Z');

describe('due state', () => {
  it('is due exactly once the rotation due date has passed', () => {
    expect(dueState({ ...base, rotationDueAt: '2026-06-01T12:00:00Z' }, now).rotationDue).toBe(true);
    expect(dueState({ ...base, rotationDueAt: '2026-06-01T12:00:01Z' }, now).rotationDue).toBe(false);
    expect(dueState(base, now).rotationDue).toBe(false);
  });

  it('splits expiring (within 14 days) from expired', () => {
    const soon = { ...base, expiresAt: '2026-06-10T00:00:00Z' };
    const late = { ...base, expiresAt: '2026-07-10T00:00:00Z' };
    const gone = { ...base, expiresAt: '2026-05-31T00:00:00Z' };
    expect(dueState(soon, now)).toMatchObject({ expiring: true, expired: false });
    expect(dueState(late, now)).toMatchObject({ expiring: false, expired: false });
    expect(dueState(gone, now)).toMatchObject({ expiring: false, expired: true });
    expect(matchesDue(gone, 'expired', now)).toBe(true);
    expect(matchesDue(soon, 'expired', now)).toBe(false);
    expect(dueCounts([soon, late, gone, { ...base, rotationDueAt: '2026-01-01T00:00:00Z' }], now)).toEqual({
      rotation: 1,
      expiring: 1,
      expired: 1,
    });
  });
});

describe('folders', () => {
  it('matches a folder and what is below it, never a sibling that shares a prefix', () => {
    expect(inFolder({ ...base, group: 'ops' }, 'ops')).toBe(true);
    expect(inFolder({ ...base, group: 'ops/db' }, 'ops')).toBe(true);
    expect(inFolder({ ...base, group: 'opsx' }, 'ops')).toBe(false);
    expect(inFolder({ ...base }, 'ops')).toBe(false);
    expect(inFolder({ ...base }, '')).toBe(true);
    expect(inFolder({ ...base, group: 'OPS/db' }, 'ops')).toBe(true);
    const folders = [
      { path: 'ops', explicit: true, hasGrants: true, restricted: true, secretCount: 0, canManage: true },
    ];
    expect(isRestrictedPath(folders, 'OPS/new')).toBe(true);
    expect(isRestrictedPath(folders, 'opsx')).toBe(false);
  });

  it('validates paths the way the server does', () => {
    expect(normalizeFolderPath(' /prod / db/ ')).toBe('prod/db');
    expect(folderPathValid('prod/db')).toBe(true);
    expect(folderPathValid('a/b/c/d/e')).toBe(false);
    expect(folderPathValid('x/%')).toBe(false);
    expect(folderPathValid('x//y')).toBe(false);
    expect(folderPathValid('a'.repeat(33))).toBe(false);
  });
});

describe('lifecycle edits', () => {
  it('parses tags and sends only the fields that changed', () => {
    expect(parseTags('Prod, db  prod')).toEqual(['prod', 'db']);
    const before = draftFromSecret({ ...base, tags: ['a'], rotateEveryDays: 30 });
    expect(lifecycleChanges(before, before)).toEqual({});
    expect(lifecycleChanges(before, { ...before, rotateEveryDays: 0 })).toEqual({ rotateEveryDays: 0 });
    expect(lifecycleChanges(before, { ...before, tagsText: 'a, b' })).toEqual({ tags: ['a', 'b'] });
  });
});

describe('folder grant rows', () => {
  it('round-trips the server grants through the editor rows', () => {
    const grants = [
      { principalType: 'role' as const, principalId: 'r1', action: 'view' as const, principalName: 'Ops' },
      { principalType: 'role' as const, principalId: 'r1', action: 'use' as const, principalName: 'Ops' },
      { principalType: 'user' as const, principalId: 'u1', action: 'reveal' as const },
    ];
    const rows = grantRows(grants);
    expect(rows).toHaveLength(2);
    expect(rows[0]).toMatchObject({ name: 'Ops', actions: ['view', 'use'] });
    expect(rowsToGrants(rows)).toEqual(grants.map(({ principalName: _drop, ...g }) => g));
    const cleared = toggleAction(toggleAction(rows, 0, 'view'), 0, 'use');
    expect(rowsToGrants(cleared)).toEqual([{ principalType: 'user', principalId: 'u1', action: 'reveal' }]);
  });
});
