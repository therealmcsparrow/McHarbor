// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { authModule } from '@core/auth/module';
import { defineModule } from '@core/module/defineModule';
import { moduleRegistry } from '@core/module/registry';
import type { ModuleDefinition } from '@core/module/types';
import { pluginsModule } from '@core/plugins/module';
import { MaintenanceBanner } from '@resources/components/maintenance/MaintenanceBanner';

// Composition root: the one place that discovers every module. Each `module.ts` holds metadata,
// `lazy()` pages and slot components only, so importing them all eagerly costs no page code.
const discovered = import.meta.glob<ModuleDefinition>('../../modules/*/module.ts', { eager: true, import: 'default' });

function MaintenanceShellBanner() {
  return <MaintenanceBanner className="mx-4 mt-3" />;
}

const shellModule = defineModule({
  id: 'core.shell',
  order: -10,
  namespaces: ['auth', 'host', 'ai', 'scim'],
  slots: { 'app.banner': [{ id: 'maintenance', order: 50, component: MaintenanceShellBanner }] },
});

/** discoveredModules returns every module declaration, refusing one whose id is not its folder name. */
export function discoveredModules(): ModuleDefinition[] {
  return Object.entries(discovered).map(([file, def]) => {
    const folder = /modules\/([^/]+)\/module\.ts$/.exec(file)?.[1];
    if (folder !== def.id) throw new Error(`${file} declares id "${def.id}"; a module's id is its folder name`);
    return def;
  });
}

moduleRegistry.add(authModule, pluginsModule, shellModule, ...discoveredModules());
