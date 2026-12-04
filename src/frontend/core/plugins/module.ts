// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';
import { PluginTabSlotEntry } from './PluginTabPanel';

// One static route covers every installed plugin: PluginPageHost reads `:slug` from params,
// lazy-loads the matching UMD bundle and owns 404 handling for unknown slugs.
const PluginPageHost = lazy(() => import('./PluginPageHost').then((m) => ({ default: m.PluginPageHost })));

export const pluginsModule = defineModule({
  id: 'core.plugins',
  order: -10,
  namespaces: ['plugins'],
  routes: [{ path: 'plugins/:slug/*', page: PluginPageHost, handle: SCROLL.data }],
  slots: { 'page.pluginTab': [{ id: 'panel', component: PluginTabSlotEntry }] },
});
