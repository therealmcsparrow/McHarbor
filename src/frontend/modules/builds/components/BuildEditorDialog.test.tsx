// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { BuildEditorDialog } from './BuildEditorDialog';
import type { BuildDefinition } from '../hooks/useBuilds';

class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

function stored(over: Partial<BuildDefinition>): BuildDefinition {
  return {
    id: 'd1',
    name: 'web',
    repoUrl: 'https://git.example.com/a.git',
    ref: 'main',
    gitUsername: '',
    gitTokenRef: '',
    contextPath: '.',
    dockerfilePath: 'Dockerfile',
    builder: 'dockerfile',
    planNetwork: false,
    target: '',
    buildArgs: {},
    platforms: ['linux/amd64', 'linux/arm64'],
    tagTemplates: ['latest'],
    repository: 'registry.example.com/a',
    push: false,
    noCache: false,
    builderEnvironmentId: 'env-1',
    schedule: '',
    scheduleEnabled: false,
    redeployStacks: false,
    webhookConfigured: false,
    lastStatus: '',
    createdBy: 'admin',
    createdAt: '',
    updatedAt: '',
    ...over,
  };
}

function builders(multiPlatform: string) {
  server.use(
    http.get('*/api/builds/builders', () =>
      HttpResponse.json({
        success: true,
        data: [{ id: 'b1', environmentId: 'env-1', createdBy: 'admin', createdAt: '', multiPlatform }],
      }),
    ),
  );
}

describe('Build editor platforms', () => {
  beforeEach(() => grantPermissions(['builds.view', 'builds.manage', 'stacks.manage']));

  it('refuses two platforms without push and accepts them once push is on', async () => {
    builders('ready');
    let saved = 0;
    server.use(
      http.put('*/api/builds/d1', () => {
        saved++;
        return HttpResponse.json({ success: true, data: stored({ push: true }) });
      }),
    );
    renderWithProviders(<BuildEditorDialog open definition={stored({})} onClose={() => {}} />);

    expect(await screen.findByRole('alert')).toHaveTextContent('A build for several platforms must push');
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    await userEvent.click(save);
    expect(saved).toBe(0);

    await userEvent.click(screen.getByRole('switch', { name: 'Push to the registry' }));
    expect(screen.queryByRole('alert')).toBeNull();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled());
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(saved).toBe(1));
  });

  it('hides the Dockerfile fields for a buildpack and saves the picked builder', async () => {
    builders('ready');
    let body: { builder?: string; dockerfilePath?: string; target?: string } = {};
    server.use(
      http.put('*/api/builds/d1', async ({ request }) => {
        body = (await request.json()) as typeof body;
        return HttpResponse.json({ success: true, data: stored({ builder: 'nixpacks' }) });
      }),
    );
    renderWithProviders(
      <BuildEditorDialog
        open
        definition={stored({ platforms: ['linux/amd64'], dockerfilePath: 'deploy/Dockerfile', target: 'prod' })}
        onClose={() => {}}
      />,
    );
    expect(await screen.findByLabelText('Dockerfile path')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Build with' }));
    await userEvent.click(await screen.findByText('Nixpacks'));
    expect(screen.queryByLabelText('Dockerfile path')).toBeNull();
    expect(screen.queryByLabelText('Build stage')).toBeNull();

    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(body.builder).toBe('nixpacks'));
    expect([body.dockerfilePath, body.target]).toEqual(['Dockerfile', '']);
  });

  it('refuses two platforms on Railpack, naming why', async () => {
    builders('ready');
    renderWithProviders(
      <BuildEditorDialog
        open
        definition={stored({ push: true, builder: 'railpack', planNetwork: true })}
        onClose={() => {}}
      />,
    );
    expect(await screen.findByRole('alert')).toHaveTextContent('Railpack builds one platform at a time');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('keeps Railpack unsaveable until the planning network is allowed, and shows the switch for buildpacks only', async () => {
    builders('ready');
    renderWithProviders(
      <BuildEditorDialog
        open
        definition={stored({ push: true, builder: 'railpack', platforms: ['linux/amd64'] })}
        onClose={() => {}}
      />,
    );
    expect(await screen.findByRole('alert')).toHaveTextContent('Turn on Allow network during planning');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await userEvent.click(screen.getByRole('switch', { name: 'Allow network during planning' }));
    expect(screen.queryByRole('alert')).toBeNull();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled());
  });

  it('does not offer the planning-network switch on a Dockerfile build', async () => {
    builders('ready');
    renderWithProviders(
      <BuildEditorDialog open definition={stored({ platforms: ['linux/amd64'] })} onClose={() => {}} />,
    );
    expect(await screen.findByLabelText('Dockerfile path')).toBeInTheDocument();
    expect(screen.queryByRole('switch', { name: 'Allow network during planning' })).toBeNull();
  });

  it('names the agent requirement when the builder cannot run buildx', async () => {
    builders('unsupported');
    renderWithProviders(<BuildEditorDialog open definition={stored({ push: true })} onClose={() => {}} />);
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'an agent at 2026.12.01 or newer with the docker buildx plugin',
    );
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});
