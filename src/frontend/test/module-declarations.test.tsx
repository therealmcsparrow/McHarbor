// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import '@core/router/modules';
import { PERM } from '@core/auth/permissionKeys';
import { moduleRegistry } from '@core/module/registry';
import { loadLanguageResources, staticNamespaces } from '@core/i18n/i18n';
import i18n from 'i18next';
import { BUILTIN_WIDGET_DEFINITIONS } from '@resources/widgets/catalog';
import { NODE_DEFINITIONS } from '@resources/nodes/registry';
import { widgetCatalogue } from '@modules/dashboard/widgets/registry';

// The namespace list was hand-kept in core/i18n/i18n.ts before modules declared `namespaces`;
// these are the 37 it held plus the namespaces of modules added since (importer, envmigrate), so a module that
// drops a declaration fails here.
const HAND_LIST = [
  'common',
  'auth',
  'containers',
  'images',
  'volumes',
  'networks',
  'stacks',
  'secrets',
  'environments',
  'settings',
  'dashboard',
  'terminal',
  'security',
  'docker',
  'host',
  'gitops',
  'abac',
  'ai',
  'plugins',
  'enterprise',
  'scim',
  'license',
  'database',
  'oncall',
  'reconciler',
  'instancebackup',
  'encryption',
  'incidents',
  'support',
  'compliance',
  'compliancepacks',
  'envref',
  'audit',
  'access',
  'runbooks',
  'statuspages',
  'demo',
  'workflows',
  'configsync',
  'availability',
  'importer',
  'envmigrate',
  'leakscan',
  'unseal',
  'passkeys',
];

describe('module declarations replace the hand lists', () => {
  it('loads the same i18n namespaces the hand list did', async () => {
    expect([...staticNamespaces()].sort()).toEqual([...HAND_LIST].sort());
    await loadLanguageResources('en');
    for (const ns of HAND_LIST) expect(i18n.hasResourceBundle('en', ns), ns).toBe(true);
  });

  it('declares a component for every built-in dashboard widget type', () => {
    const contributed = moduleRegistry.slot('dashboard.widget');
    expect(contributed.map((c) => c.id).sort()).toEqual(BUILTIN_WIDGET_DEFINITIONS.map((d) => d.id as string).sort());
    for (const def of BUILTIN_WIDGET_DEFINITIONS) {
      const entry = contributed.find((c) => c.id === def.id);
      expect(entry?.meta?.defaultSize).toEqual(def.defaultSize);
      expect(widgetCatalogue().find((d) => d.id === def.id)?.component).toBe(entry?.component);
    }
  });

  it('declares the workflow node catalogue lazily', async () => {
    const [source] = moduleRegistry.nodes();
    expect(source).toBeDefined();
    expect(await source?.load()).toBe(NODE_DEFINITIONS);
  });

  it('declares only real permission keys, and every key its nav and commands gate on', () => {
    const real = new Set<string>(Object.values(PERM));
    for (const key of moduleRegistry.permissions()) expect(real.has(key), key).toBe(true);
    for (const def of moduleRegistry.modules()) {
      const gated = [...(def.nav ?? []), ...(def.commands ?? [])].flatMap((i) => [i.permission ?? []].flat());
      for (const key of gated) expect(def.permissions ?? [], `${def.id} ${key}`).toContain(key);
    }
  });
});
