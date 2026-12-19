// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import { i18n } from '../i18n';
import { grantPermissions } from '../permissions';
import { renderWithProviders } from '../render';
import { server } from '../server';
import gitopsBundle from '../../../plugins/Plugins/addon-kubernetes/i18n/en/gitops.json';
import { ArgoSyncDialog } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/gitops/ArgoSyncDialog';
import { ArgoApplicationsTable } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/gitops/ArgoApplicationsTable';
import { ArgoSettingsDialog } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/gitops/ArgoSettingsDialog';
import type {
  ArgoApplication,
  ArgoSettings,
} from '../../../plugins/Plugins/addon-kubernetes/frontend/src/gitops-types';

const SYNC_PATH = '*/api/kubernetes/gitops/argocd/applications/argocd/shop/sync';
const target = { namespace: 'argocd', name: 'shop' };
const noToken: ArgoSettings = {
  clusterId: 'c1',
  serverUrl: '',
  hasToken: false,
  hasCaCert: false,
  defaultSyncVia: 'kubernetes',
};
const withToken: ArgoSettings = {
  ...noToken,
  serverUrl: 'https://argocd.example',
  hasToken: true,
  defaultSyncVia: 'argocd',
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', gitopsBundle, true, true);
});

function captureSync() {
  const calls = vi.fn();
  server.use(
    http.post(SYNC_PATH, async ({ request }) => {
      calls(await request.json());
      return HttpResponse.json({ success: true, data: {} });
    }),
  );
  return calls;
}

describe('ArgoSyncDialog path and prune', () => {
  it('offers only the Kubernetes API without a token, and says it bypasses Argo CD', async () => {
    grantPermissions(['kubernetes.gitops.manage']);
    renderWithProviders(<ArgoSyncDialog target={target} settings={noToken} open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/no Argo CD API token/)).toBeInTheDocument();
    expect(within(dialog).getByText(/bypasses Argo CD's sync windows and RBAC/)).toBeInTheDocument();
    expect(within(dialog).queryByRole('combobox')).not.toBeInTheDocument();
  });

  it("takes the cluster's default path when a token exists", async () => {
    grantPermissions(['kubernetes.gitops.manage']);
    const calls = captureSync();
    const user = userEvent.setup();
    renderWithProviders(<ArgoSyncDialog target={target} settings={withToken} open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/Argo CD's RBAC, sync windows and source checks apply/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Sync' }));
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ via: 'argocd', revision: '', prune: false });
  });

  it('offers no single revision for a multi-source application', async () => {
    grantPermissions(['kubernetes.gitops.manage']);
    const calls = captureSync();
    const user = userEvent.setup();
    renderWithProviders(
      <ArgoSyncDialog target={target} settings={noToken} sourceCount={2} open onOpenChange={vi.fn()} />,
    );
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/each syncs at its own target revision/)).toBeInTheDocument();
    expect(within(dialog).queryByRole('textbox')).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Sync' }));
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ via: 'kubernetes', revision: '', prune: false });
  });

  it('warns that moving the connection to another host drops the stored token', async () => {
    grantPermissions(['kubernetes.clusters.manage']);
    const user = userEvent.setup();
    renderWithProviders(<ArgoSettingsDialog settings={withToken} open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    const url = within(dialog).getByLabelText('Argo CD server URL');
    await user.clear(url);
    await user.type(url, 'https://argocd.example/prefix');
    expect(within(dialog).queryByText(/saving removes the stored token/)).not.toBeInTheDocument();
    await user.clear(url);
    await user.type(url, 'https://other.example');
    expect(within(dialog).getByText(/saving removes the stored token/)).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText('API token'), 'new-token');
    expect(within(dialog).queryByText(/saving removes the stored token/)).not.toBeInTheDocument();
  });

  it('keeps prune off and names kubernetes.delete when it is missing', async () => {
    grantPermissions(['kubernetes.gitops.manage']);
    const calls = captureSync();
    const user = userEvent.setup();
    renderWithProviders(<ArgoSyncDialog target={target} settings={noToken} open initialPrune onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    const prune = within(dialog).getByRole('switch');
    expect(prune).toBeDisabled();
    expect(prune).not.toBeChecked();
    expect(within(dialog).getByText('Requires the kubernetes.delete permission')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Sync' }));
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ via: 'kubernetes', revision: '', prune: false });
  });
});

const failedApp: ArgoApplication = {
  namespace: 'argocd',
  name: 'shop',
  project: 'default',
  repoUrl: 'https://git.example/apps.git',
  path: 'apps/shop',
  targetRevision: 'main',
  sourceCount: 1,
  syncStatus: 'OutOfSync',
  healthStatus: 'Degraded',
  autoSync: false,
  operationRunning: false,
  lastOperation: { phase: 'Failed', message: 'one or more objects failed to apply: deployments.apps "api" is invalid' },
  driftCount: 2,
  pruneCount: 1,
};

describe('ArgoApplicationsTable row gates', () => {
  it('disables Sync and Refresh without kubernetes.gitops.manage, naming the key', async () => {
    grantPermissions(['kubernetes.view']);
    const onSync = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(
      <ArgoApplicationsTable applications={[failedApp]} onSync={onSync} onRefresh={vi.fn()} onDetails={vi.fn()} />,
    );
    const sync = screen.getByRole('button', { name: 'Sync' });
    expect(sync).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeDisabled();
    await user.click(sync);
    expect(onSync).not.toHaveBeenCalled();
    await user.hover(sync.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the kubernetes.gitops.manage permission')).not.toHaveLength(0);
  });

  it('enables them with the key, and keeps a failed operation behind StatusError', async () => {
    grantPermissions(['kubernetes.view', 'kubernetes.gitops.manage']);
    const onSync = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(
      <ArgoApplicationsTable applications={[failedApp]} onSync={onSync} onRefresh={vi.fn()} onDetails={vi.fn()} />,
    );
    await user.click(screen.getByRole('button', { name: 'Sync' }));
    expect(onSync).toHaveBeenCalledWith({ namespace: 'argocd', name: 'shop' });
    expect(screen.getByText('2 out of sync')).toBeInTheDocument();
    expect(screen.getByText('1 to prune')).toBeInTheDocument();
    expect(screen.queryByText(/is invalid/)).not.toBeInTheDocument();
  });
});
