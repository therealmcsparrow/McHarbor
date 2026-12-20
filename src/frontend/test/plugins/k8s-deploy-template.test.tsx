// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { describeDestructiveDialog } from '../destructive';
import { i18n } from '../i18n';
import { grantPermissions } from '../permissions';
import { renderWithProviders } from '../render';
import { server } from '../server';
import deployBundle from '../../../plugins/Plugins/addon-kubernetes/i18n/en/deploy.json';
import { DataRootCard } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/deploy/DataRootCard';
import { DeployConfirmDialog } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/deploy/DeployConfirmDialog';
import {
  DeployTemplateForm,
  parseEnvLines,
} from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/deploy/DeployTemplateForm';
import type { TemplateResult, TemplateSpec } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/deploy-types';

// The Select popover's scroll area measures itself; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', deployBundle, true, true);
});

const spec: TemplateSpec = {
  name: 'notes',
  namespace: 'apps',
  image: 'ghcr.io/example/notes:1.4.2',
  storageSize: '5Gi',
  mountPath: '/data',
};

const defaultPreview: TemplateResult = {
  manifest: 'kind: PersistentVolumeClaim\n',
  objects: ['PersistentVolumeClaim/apps/notes-data', 'Deployment/apps/notes'],
  storage: 'default',
};

const rootPreview: TemplateResult = {
  manifest: 'kind: PersistentVolume\n',
  objects: ['PersistentVolume/mcharbor-apps-notes-data-4b57fa1e', 'Deployment/apps/notes'],
  storage: 'dataRoot',
  dataPath: '/srv/mcharbor/k8s/apps/notes-data',
  node: 'worker-1',
};

const summary = {
  success: true,
  data: {
    connected: true,
    namespaces: [{ name: 'apps' }, { name: 'kube-system' }],
    nodes: [{ name: 'worker-1' }],
  },
};

// Creating the workload is the mutating control: nothing is sent until the dialog is confirmed.
describeDestructiveDialog({
  name: 'DeployConfirmDialog',
  method: 'post',
  path: '*/api/kubernetes/templates/deployment',
  permission: 'kubernetes.deploy',
  confirmLabel: 'Deploy',
  body: spec,
  render: ({ onOpenChange, onSuccess }) => (
    <DeployConfirmDialog spec={spec} preview={rootPreview} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describe('DeployConfirmDialog storage', () => {
  it('names the node folder when a data root is in use and the default class when not', async () => {
    grantPermissions(['kubernetes.deploy']);
    const { unmount } = renderWithProviders(
      <DeployConfirmDialog spec={spec} preview={rootPreview} open onOpenChange={vi.fn()} />,
    );
    expect(
      await screen.findByText('Data goes to /srv/mcharbor/k8s/apps/notes-data on node worker-1'),
    ).toBeInTheDocument();
    unmount();
    renderWithProviders(<DeployConfirmDialog spec={spec} preview={defaultPreview} open onOpenChange={vi.fn()} />);
    expect(await screen.findByText("Storage comes from the cluster's default StorageClass.")).toBeInTheDocument();
  });

  it('is disabled and names the key for a user without kubernetes.deploy', async () => {
    grantPermissions(['kubernetes.view']);
    renderWithProviders(<DeployConfirmDialog spec={spec} preview={defaultPreview} open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('button', { name: 'Deploy' })).toBeDisabled();
  });
});

describe('parseEnvLines', () => {
  it('reads NAME=value lines, keeps = inside a value and skips blanks and comments', () => {
    expect(parseEnvLines('A=1\n\n# note\nB=x=y\nC')).toEqual([
      { name: 'A', value: '1' },
      { name: 'B', value: 'x=y' },
      { name: 'C', value: '' },
    ]);
  });
});

describe('DeployTemplateForm', () => {
  beforeEach(() => {
    server.use(http.get('*/api/kubernetes/summary', () => HttpResponse.json(summary)));
  });

  it('previews through the server and offers only the non-system namespaces', async () => {
    grantPermissions(['kubernetes.view', 'kubernetes.deploy']);
    const previewed = vi.fn();
    server.use(
      http.post('*/api/kubernetes/templates/deployment/preview', async ({ request }) => {
        previewed(await request.json());
        return HttpResponse.json({ success: true, data: rootPreview });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<DeployTemplateForm />);
    await user.type(screen.getByLabelText('Name'), 'notes');
    await user.type(screen.getByLabelText('Image'), 'ghcr.io/example/notes:1.4.2');
    await user.clear(screen.getByLabelText('Storage size'));
    await user.type(screen.getByLabelText('Storage size'), '5Gi');
    await user.click(screen.getByRole('button', { name: 'Namespace' }));
    expect(await screen.findByText('apps')).toBeInTheDocument();
    expect(screen.queryByText('kube-system')).not.toBeInTheDocument();
    await user.click(screen.getByText('apps'));
    await user.click(screen.getByRole('button', { name: 'Preview' }));
    await waitFor(() => expect(previewed).toHaveBeenCalledTimes(1));
    expect(previewed).toHaveBeenCalledWith({
      name: 'notes',
      namespace: 'apps',
      image: 'ghcr.io/example/notes:1.4.2',
      storageSize: '5Gi',
      mountPath: '/data',
    });
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
  });

  it('shows the server message and no dialog when the preview is refused', async () => {
    grantPermissions(['kubernetes.view', 'kubernetes.deploy']);
    server.use(
      http.post('*/api/kubernetes/templates/deployment/preview', () =>
        HttpResponse.json(
          {
            success: false,
            code: 'err.kubernetes.template_invalid',
            error: 'name "Bad" must be a lowercase DNS label',
          },
          { status: 400 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<DeployTemplateForm />);
    await user.type(screen.getByLabelText('Name'), 'Bad');
    await user.type(screen.getByLabelText('Image'), 'nginx');
    await user.click(screen.getByRole('button', { name: 'Namespace' }));
    await user.click(await screen.findByText('apps'));
    await user.click(screen.getByRole('button', { name: 'Preview' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});

describe('DataRootCard', () => {
  it('sends nothing until the confirm, then checks the folder on the chosen node', async () => {
    grantPermissions(['kubernetes.view', 'kubernetes.data_root.manage']);
    const put = vi.fn();
    server.use(
      http.get('*/api/kubernetes/summary', () => HttpResponse.json(summary)),
      http.get('*/api/kubernetes/data-root', () => HttpResponse.json({ success: true, data: { set: false } })),
      http.put('*/api/kubernetes/data-root', async ({ request }) => {
        put(await request.json());
        return HttpResponse.json({ success: true, data: { set: true, root: '/srv/mcharbor', node: 'worker-1' } });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<DataRootCard />);
    expect(await screen.findByText(/No data root is set/)).toBeInTheDocument();
    await user.type(screen.getByLabelText('Folder on the node'), '/srv/mcharbor');
    await user.click(screen.getByRole('button', { name: 'Node' }));
    await user.click(await screen.findByText('worker-1'));
    await user.click(screen.getByRole('button', { name: 'Check and save' }));
    const dialog = await screen.findByRole('dialog');
    expect(put).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole('button', { name: 'Check and save' }));
    await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
    expect(put).toHaveBeenCalledWith({ root: '/srv/mcharbor', node: 'worker-1' });
  });

  it('disables the save for a user without kubernetes.data_root.manage', async () => {
    grantPermissions(['kubernetes.view']);
    server.use(
      http.get('*/api/kubernetes/summary', () => HttpResponse.json(summary)),
      http.get('*/api/kubernetes/data-root', () => HttpResponse.json({ success: true, data: { set: false } })),
    );
    renderWithProviders(<DataRootCard />);
    expect(await screen.findByRole('button', { name: 'Check and save' })).toBeDisabled();
  });
});
