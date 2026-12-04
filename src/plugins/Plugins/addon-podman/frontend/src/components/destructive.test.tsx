// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { describeDestructiveDialog } from '../../../../../../frontend/test/destructive';
import podmanBundle from '../../../i18n/en/podman.json';
import { KubeDownDialog } from './KubeDownDialog';
import { PodActionDialog } from './PodActionDialog';
import { QuadletStopDialog } from './QuadletStopDialog';
import { RemovePodDialog } from './RemovePodDialog';
import { RemoveQuadletDialog } from './RemoveQuadletDialog';

beforeAll(() => {
  i18n.addResourceBundle('en', 'podman', podmanBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: { snapshot: () => 'env-1', subscribe: () => () => undefined, list: () => [], subscribeList: () => () => undefined },
  };
});

describeDestructiveDialog({
  name: 'RemovePodDialog',
  method: 'delete',
  path: '*/api/podman/pods/web',
  permission: 'podman.pods.delete',
  confirmLabel: 'Remove',
  render: ({ onOpenChange, onSuccess }) => (
    <RemovePodDialog podName="web" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'PodActionDialog (stop)',
  method: 'post',
  path: '*/api/podman/pods/web/stop',
  permission: 'podman.pods.manage',
  confirmLabel: 'Stop',
  body: {},
  render: ({ onOpenChange, onSuccess }) => (
    <PodActionDialog podName="web" action="stop" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'PodActionDialog (kill)',
  method: 'post',
  path: '*/api/podman/pods/web/kill',
  permission: 'podman.pods.manage',
  confirmLabel: 'Kill',
  body: {},
  render: ({ onOpenChange, onSuccess }) => (
    <PodActionDialog podName="web" action="kill" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'KubeDownDialog',
  method: 'post',
  path: '*/api/podman/kube/down',
  permission: 'podman.kube.delete',
  confirmLabel: 'Tear down YAML',
  body: { yaml: 'kind: Pod\n', force: false },
  render: ({ onOpenChange, onSuccess }) => (
    <KubeDownDialog initialYaml={'kind: Pod\n'} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'RemoveQuadletDialog',
  method: 'delete',
  path: '*/api/podman/quadlets/web.container',
  permission: 'podman.quadlets.manage',
  confirmLabel: 'Remove',
  render: ({ onOpenChange, onSuccess }) => (
    <RemoveQuadletDialog unitName="web.container" service="web.service" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'QuadletStopDialog',
  method: 'post',
  path: '*/api/podman/quadlets/web.container/stop',
  permission: 'podman.quadlets.manage',
  confirmLabel: 'Stop',
  body: {},
  render: ({ onOpenChange, onSuccess }) => (
    <QuadletStopDialog unitName="web.container" service="web.service" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
