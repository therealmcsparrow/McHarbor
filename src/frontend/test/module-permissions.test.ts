// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { PERM } from '@core/auth/permissionKeys';
import { moduleRegistry } from '@core/module/registry';
import '@core/router/modules';

const sources = import.meta.glob<string>('../modules/*/**/*.{ts,tsx}', {
  eager: true,
  query: '?raw',
  import: 'default',
});

const PERM_USE = /\bPERM\.([A-Z0-9_]+)/g;
/** The declaration itself must not count as a use, or a key nobody uses could vouch for itself. */
const DECLARATION = /permissions:\s*\[[^\]]*\]/;

/** The permission keys a module's non-test source names through `PERM`, which is what its declaration must list. */
function usedKeys(moduleId: string): string[] {
  const keys = new Set<string>();
  for (const [path, text] of Object.entries(sources)) {
    if (!path.startsWith(`../modules/${moduleId}/`) || /\.test\.tsx?$/.test(path)) continue;
    const body = path.endsWith(`/${moduleId}/module.ts`) ? text.replace(DECLARATION, '') : text;
    for (const match of body.matchAll(PERM_USE)) {
      const value = (PERM as Record<string, string>)[match[1] ?? ''];
      if (value) keys.add(value);
    }
  }
  return [...keys].sort();
}

describe('module permission declarations', () => {
  const declared = moduleRegistry.modules().filter((d) => !d.id.startsWith('core.'));

  it('finds the modules it checks', () => {
    expect(declared.length).toBeGreaterThan(10);
    expect(Object.keys(sources).length).toBeGreaterThan(500);
  });

  it.each(declared.map((d) => [d.id, d.permissions ?? []] as const))(
    '%s declares exactly the keys its source uses',
    (id, permissions) => {
      expect([...permissions].sort()).toEqual(usedKeys(id));
    },
  );

  it('derives a key from source, so a new PERM use with no declaration fails', () => {
    const fake = 'if (!allowed(PERM.ROLES_VIEW)) return; PERM.NOT_A_KEY_AT_ALL; PERM.WORKFLOWS_RUN';
    const found = [...fake.matchAll(PERM_USE)].map((m) => (PERM as Record<string, string>)[m[1] ?? '']).filter(Boolean);
    expect(found).toEqual([PERM.ROLES_VIEW, PERM.WORKFLOWS_RUN]);
  });
});
