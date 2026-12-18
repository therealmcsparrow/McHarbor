// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { PipelineFormDialog } from './PipelineFormDialog';
import { PreviewsPanel } from './PreviewsPanel';
import type { GitOpsPipeline, GitOpsPRPreview } from '../types';

const pipeline: GitOpsPipeline = {
  id: 'pipe-1',
  name: 'web',
  repoId: 'repo-1',
  description: '',
  enabled: true,
  triggerType: 'pr_preview',
  stages: [
    {
      id: 'stage-1',
      pipelineId: 'pipe-1',
      stageName: 'preview',
      stageIndex: 0,
      targetEnvironmentId: 'env-1',
      deployMode: 'pr_preview',
      branch: 'main',
      composePath: '',
      requiresApproval: false,
      createdAt: '',
      updatedAt: '',
    },
  ],
  createdAt: '',
  updatedAt: '',
  previewBaseDomain: 'preview.example.com',
  previewHostnameTemplate: '',
  previewOwnerUserId: 'user-1',
  previewRouteProvider: '',
  previewRouteEnvironmentId: '',
  previewRouteTarget: '',
  previewRoutePort: 0,
};

const environments = [
  { id: 'env-1', name: 'Local' },
  { id: 'env-edge', name: 'Edge' },
];

const preview: GitOpsPRPreview = {
  id: 'prev-1',
  pipelineId: 'pipe-1',
  repoId: 'repo-1',
  prNumber: '7',
  prTitle: 'Add login',
  sourceBranch: 'feature/login',
  targetBranch: 'main',
  commitSha: 'deadbeef',
  previewEnvironmentId: 'env-1',
  stackName: 'preview-web-pr-7',
  status: 'active',
  url: 'https://tunnel.example.net/pr-7',
  expiresAt: '',
  tornDownBy: '',
  lastError: '',
  commentError: '',
  openedAt: '2026-09-27T00:00:00Z',
  closedAt: '',
  routeProvider: 'proxy-b',
  routeEnvironmentId: 'env-edge',
  routeHostname: 'pr-7.preview.example.com',
  routeStatus: 'active',
  routeWarning: '',
};

describe('preview routing settings', () => {
  const saved = vi.fn();

  beforeAll(() => {
    // The select's popover measures itself; jsdom has no ResizeObserver.
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
  });

  afterAll(() => {
    vi.unstubAllGlobals();
  });

  beforeEach(() => {
    saved.mockReset();
    grantPermissions(['gitops.view', 'gitops.manage']);
    server.use(
      http.get('*/api/gitops/hostname-providers', () =>
        HttpResponse.json({ success: true, data: [{ plugin: 'proxy-a' }, { plugin: 'proxy-b' }] }),
      ),
      http.get('*/api/users', () =>
        HttpResponse.json({
          success: true,
          data: { items: [{ id: 'user-1', username: 'ops', displayName: null }], total: 1, page: 1, perPage: 100 },
        }),
      ),
      http.put('*/api/gitops/pipelines/pipe-1', async ({ request }) => {
        saved(await request.json());
        return HttpResponse.json({ success: true, data: pipeline });
      }),
    );
  });

  function mount(p: GitOpsPipeline = pipeline) {
    renderWithProviders(
      <PipelineFormDialog
        open
        onOpenChange={vi.fn()}
        pipeline={p}
        repos={[{ id: 'repo-1', name: 'repo' }]}
        environments={environments}
      />,
    );
  }

  it('offers the providers the server reports and saves the one picked with its route', async () => {
    const user = userEvent.setup();
    mount();

    await user.click(await screen.findByRole('button', { name: 'Hostname provider' }));
    expect(await screen.findByRole('button', { name: 'proxy-a' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'proxy-b' }));

    await user.click(await screen.findByRole('button', { name: "Provider's environment" }));
    await user.click(await screen.findByRole('button', { name: 'Edge' }));
    await user.type(screen.getByRole('textbox', { name: 'Container to proxy to' }), 'web-1');
    await user.type(screen.getByLabelText('Container port'), '8080');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
    const body = saved.mock.calls[0]?.[0] as { preview: Record<string, unknown> };
    expect(body.preview).toMatchObject({
      routeProvider: 'proxy-b',
      routeEnvironmentId: 'env-edge',
      routeTarget: 'web-1',
      routePort: 8080,
      ownerUserId: 'user-1',
      baseDomain: 'preview.example.com',
    });
  });

  it('keeps the provider empty (informational URL) unless one is chosen', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: 'Save changes' }));
    await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
    const body = saved.mock.calls[0]?.[0] as { preview: Record<string, unknown> };
    expect(body.preview.routeProvider).toBe('');
  });

  it('says so when no installed plugin provides hostnames', async () => {
    server.use(http.get('*/api/gitops/hostname-providers', () => HttpResponse.json({ success: true, data: [] })));
    mount();
    expect(await screen.findByText('No installed plugin provides hostnames')).toBeInTheDocument();
  });

  it('does not show the routing fields for a pipeline that is not a PR preview', async () => {
    mount({ ...pipeline, triggerType: 'auto' });
    await screen.findByRole('button', { name: 'Save changes' });
    expect(screen.queryByText('Preview routing')).not.toBeInTheDocument();
  });

  it('disables the choice and the save without gitops.manage', async () => {
    grantPermissions(['gitops.view']);
    mount();
    expect(await screen.findByRole('button', { name: 'Hostname provider' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
  });
});

describe('previews list route', () => {
  beforeEach(() => {
    grantPermissions(['gitops.view', 'gitops.delete']);
  });

  it("links the provider's URL and names the provider", () => {
    renderWithProviders(<PreviewsPanel previews={[preview]} />);
    expect(screen.getByRole('link', { name: 'https://tunnel.example.net/pr-7' })).toHaveAttribute(
      'href',
      'https://tunnel.example.net/pr-7',
    );
    expect(screen.getByText('Routed by proxy-b')).toBeInTheDocument();
  });

  it('surfaces the warning behind the error control when a preview kept its informational URL', async () => {
    const user = userEvent.setup();
    const warned: GitOpsPRPreview = {
      ...preview,
      routeProvider: '',
      routeHostname: '',
      routeWarning: 'route conflicts with an existing host; the preview keeps its informational URL',
    };
    renderWithProviders(<PreviewsPanel previews={[warned]} />);
    expect(screen.queryByText(/Routed by/)).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Preview route problem')).toBeInTheDocument();
    expect(within(dialog).getByText(/route conflicts with an existing host/)).toBeInTheDocument();
  });
});
