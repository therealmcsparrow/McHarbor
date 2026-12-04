// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { IconBox } from '@tabler/icons-react';
import { describe, expect, it } from 'vitest';
import { defineModule } from '@core/module/defineModule';
import { createModuleRegistry } from '@core/module/registry';
import type { PluginMenuItem } from '@core/plugins/loader';
import { hostNav, navTree } from './sidebar-data';

function plugin(path: string, parent?: string): PluginMenuItem {
  return { path, label_ns: 'acme', label_key: path.slice(1), icon: 'IconBox', parent } as PluginMenuItem;
}

describe('sidebar nav tree', () => {
  it('builds nothing but empty lists from an empty registry', () => {
    expect(hostNav(createModuleRegistry())).toEqual({ beforePlugins: [], afterPlugins: [], dock: [] });
  });

  it('places plugin sections after the host groups and before Deliver', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'm',
        nav: [
          { section: 'deliver', order: 10, to: '/environments', labelKey: 'nav.environments', icon: IconBox },
          { section: 'docker', order: 10, to: '/containers', labelKey: 'nav.containers', icon: IconBox },
          { section: 'dashboard', order: 10, to: '/dashboard', labelKey: 'nav.dashboard', icon: IconBox },
          { section: 'dock', order: 10, to: '/settings', labelKey: 'nav.settings', icon: IconBox },
        ],
      }),
    );
    const tree = navTree(hostNav(registry), [plugin('/plugins/acme/a', 'compute'), plugin('/plugins/acme/b')]);
    expect(tree.map((s) => s.id)).toEqual(['dashboard', 'docker', 'plugin:compute', 'plugins', 'deliver']);
    expect(tree[0]!.labelKey).toBeUndefined();
    expect(tree[2]!.items[0]).toMatchObject({ to: '/plugins/acme/a', labelKey: 'acme:plugins/acme/a' });
    expect(hostNav(registry).dock.map((i) => i.to)).toEqual(['/settings']);
  });

  it('leaves out a host group no module fills, such as a withdrawn Enterprise section', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'm',
        nav: [{ section: 'operate', order: 10, to: '/logs', labelKey: 'nav.logs', icon: IconBox }],
      }),
    );
    expect(hostNav(registry).beforePlugins.map((s) => s.id)).toEqual(['operate']);
  });
});
