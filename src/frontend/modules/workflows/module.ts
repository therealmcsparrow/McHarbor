// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconGitMerge } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';
import { PluginNodesBridge } from './components/PluginNodesBridge';

const WorkflowsPage = lazy(() => import('./pages/WorkflowsPage'));
const CustomNodesPage = lazy(() => import('./pages/CustomNodesPage'));
const WorkflowEditorPage = lazy(() => import('./pages/WorkflowEditorPage'));
const WorkflowRunsPage = lazy(() => import('./pages/WorkflowRunsPage'));

export default defineModule({
  id: 'workflows',
  namespaces: ['workflows'],
  nodes: [{ load: () => import('@resources/nodes/registry').then((m) => m.NODE_DEFINITIONS) }],
  permissions: [
    PERM.COMMUNICATIONS_VIEW,
    PERM.CUSTOM_NODES_MANAGE,
    PERM.CUSTOM_NODES_VIEW,
    PERM.SCANS_VIEW,
    PERM.WORKFLOWS_DELETE,
    PERM.WORKFLOWS_MANAGE,
    PERM.WORKFLOWS_RUN,
    PERM.WORKFLOWS_VIEW,
  ],
  commands: [{ order: 130, to: '/workflows', labelKey: 'nav.workflows', icon: IconGitMerge }],
  routes: [
    { path: 'workflows', page: WorkflowsPage, handle: SCROLL.data },
    { path: 'workflows/custom-nodes', page: CustomNodesPage, handle: SCROLL.data },
    { path: 'workflows/:id', page: WorkflowEditorPage, handle: SCROLL.dataFlush },
    { path: 'workflows/:id/runs', page: WorkflowRunsPage, handle: SCROLL.data },
  ],
  nav: [
    {
      section: 'operate',
      order: 100,
      to: '/workflows',
      labelKey: 'nav.workflows',
      icon: IconGitMerge,
      permission: PERM.WORKFLOWS_VIEW,
    },
  ],
  slots: {
    'app.pluginBridge': [{ id: 'nodes', order: 20, component: PluginNodesBridge }],
  },
});
