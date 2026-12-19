// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter, Route, Routes } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createModuleRegistry } from '@core/module/registry';
import { Slot } from '@core/module/Slot';
import envmigrateModule from '../module';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import MigratePage from './MigratePage';

const failure =
  'verification failed: web_data has 3 files and 300 bytes on the source, 2 files and 200 bytes on the target';

function migration(over: Record<string, unknown>) {
  return {
    id: 'm1',
    sourceEnv: 'old',
    targetEnv: 'new',
    mode: 'per_stack',
    status: 'planned',
    autoRollback: true,
    deepVerify: false,
    createdAt: '',
    items: [],
    plan: {
      sourceEnv: 'old',
      targetEnv: 'new',
      sourceName: 'Old host',
      targetName: 'New host',
      mode: 'per_stack',
      route: 'docker_copy',
      copyAvailable: true,
      stacks: [
        {
          id: 's1',
          name: 'web',
          group: 'web',
          volumes: [],
          folders: [],
          ports: [],
          services: 1,
          running: true,
          bytes: 2048,
          files: 3,
          downtimeSeconds: 90,
          blocked: false,
        },
      ],
      containers: [],
      secrets: [{ id: 'x', name: 'SMTP_PASSWORD', action: 'copy', stacks: ['web'] }],
      folders: [
        { path: '/opt/web', stacks: ['web'], dataRoot: false, selected: false, refused: false, files: 0, bytes: 0 },
      ],
      notMoved: [{ kind: 'container', name: 'ingress', reason: 'plugin_managed' }],
      findings: [{ code: 'docker_copy_fallback', severity: 'warning' }],
      totalBytes: 2048,
      throughputBps: 1048576,
    },
    ...over,
  };
}

const planned = vi.fn();

function mount(entry: string, data: Record<string, unknown>) {
  server.use(
    http.get('*/api/envmigrate/m1', () => HttpResponse.json({ success: true, data })),
    http.get('*/api/envmigrate', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/environments', () =>
      HttpResponse.json({
        success: true,
        data: [
          { id: 'old', name: 'Old host' },
          { id: 'new', name: 'New host' },
        ],
      }),
    ),
    http.post('*/api/envmigrate/plan', async ({ request }) => {
      planned(await request.json());
      return HttpResponse.json({ success: true, data: migration({}) });
    }),
  );
  renderWithProviders(
    <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route path="/environments/:id/migrate" element={<MigratePage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('MigratePage', () => {
  beforeEach(() => {
    planned.mockReset();
    grantPermissions(['environments.migrate', 'environments.manage']);
  });

  it('shows the plan: sizes, downtime, findings, secrets by name, folders and what is not moved', async () => {
    mount('/environments/old/migrate?m=m1', migration({}));
    expect(await screen.findByText('1m 30s')).toBeInTheDocument();
    expect(
      screen.getByText('An agent is older than the pull transfer; data goes through the slower Docker copy'),
    ).toBeInTheDocument();
    expect(screen.getByText('SMTP_PASSWORD')).toBeInTheDocument();
    expect(screen.getByText('Managed by a plugin: re-install it on the new host')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Start the move' })).toBeEnabled();
  });

  it('refuses to start a plan with a blocking finding and re-plans with the ticked folder', async () => {
    const data = migration({});
    (data.plan as { findings: unknown[] }).findings = [
      { code: 'port_clash', severity: 'blocking', subject: 'web', detail: '8080/tcp' },
    ];
    mount('/environments/old/migrate?m=m1', data);
    const user = userEvent.setup();
    expect(await screen.findByRole('button', { name: 'Start the move' })).toBeDisabled();
    expect(screen.getByText('Fix the blocking findings and plan again before starting.')).toBeInTheDocument();
    await user.click(screen.getByRole('checkbox', { name: '/opt/web' }));
    await user.click(screen.getByRole('button', { name: 'Plan again' }));
    await waitFor(() => expect(planned).toHaveBeenCalledTimes(1));
    expect(planned).toHaveBeenCalledWith(
      expect.objectContaining({ sourceEnv: 'old', targetEnv: 'new', folders: ['/opt/web'] }),
    );
  });

  it("shows a failed item's server message behind StatusError and offers its rollback", async () => {
    const data = migration({
      status: 'failed',
      items: [
        {
          id: 'i1',
          kind: 'stack',
          ref: 'web',
          groupKey: 'web',
          status: 'failed',
          bytesTotal: 300,
          bytesDone: 300,
          srcFiles: 3,
          dstFiles: 2,
          verify: {},
          error: failure,
        },
      ],
    });
    mount('/environments/old/migrate?m=m1', data);
    const user = userEvent.setup();
    expect(await screen.findByRole('button', { name: 'Roll back' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Remove old containers' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Remove old volumes' })).toBeDisabled();
    expect(screen.queryByText(failure)).not.toBeInTheDocument();
    const [view] = screen.getAllByRole('button', { name: 'View the error' });
    if (!view) throw new Error('no error button');
    await user.click(view);
    expect(await screen.findByText(failure)).toBeInTheDocument();
  });

  it("shows a commit row's leftovers behind StatusError and blocks retiring while an item did not move", async () => {
    const leftover = '1 container(s) still on Old host: removing container web-1: device busy';
    const data = migration({
      status: 'done',
      committedContainers: '',
      items: [
        {
          id: 'i1',
          kind: 'stack',
          ref: 'web',
          groupKey: 'web',
          status: 'done',
          bytesTotal: 0,
          bytesDone: 0,
          srcFiles: 0,
          dstFiles: 0,
          verify: { commitError: leftover },
        },
        {
          id: 'i2',
          kind: 'stack',
          ref: 'api',
          groupKey: 'api',
          status: 'rolled_back',
          bytesTotal: 0,
          bytesDone: 0,
          srcFiles: 0,
          dstFiles: 0,
          verify: {},
          error: 'up failed',
        },
      ],
    });
    mount('/environments/old/migrate?m=m1', data);
    const user = userEvent.setup();
    expect(await screen.findByText('Not removed')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retire Old host' })).toBeDisabled();
    expect(screen.queryByText(leftover)).not.toBeInTheDocument();
    // web's row comes first, so its leftovers are the first error button.
    const [first] = screen.getAllByRole('button', { name: 'View the error' });
    if (!first) throw new Error('no error button');
    await user.click(first);
    expect(await screen.findByText(leftover)).toBeInTheDocument();
  });

  it('offers neither rollback nor cancel for an item whose old copy a commit already removed', async () => {
    const row = { groupKey: 'g', bytesTotal: 0, bytesDone: 0, srcFiles: 0, dstFiles: 0 };
    const data = migration({
      status: 'done',
      items: [
        { ...row, id: 'i1', kind: 'container', ref: 'c1', status: 'done', verify: { sourceRemoved: true } },
        { ...row, id: 'i2', kind: 'stack', ref: 'web', status: 'done', verify: {} },
      ],
    });
    mount('/environments/old/migrate?m=m1', data);
    expect(await screen.findByText('Old copy removed')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Roll back' })).toHaveLength(1);
    expect(screen.queryByRole('button', { name: 'Cancel move' })).not.toBeInTheDocument();
  });

  it('shows the overview entry point only to a viewer with environments.migrate', async () => {
    const registry = createModuleRegistry();
    registry.add(envmigrateModule);
    const view = renderWithProviders(
      <MemoryRouter>
        <Slot name="environment.overview" registry={registry} props={{ envId: 'old' }} />
      </MemoryRouter>,
    );
    expect(await screen.findByRole('link', { name: 'Plan a move' })).toHaveAttribute(
      'href',
      '/environments/old/migrate',
    );
    view.unmount();
    grantPermissions([]);
    renderWithProviders(
      <MemoryRouter>
        <Slot name="environment.overview" registry={registry} props={{ envId: 'old' }} />
      </MemoryRouter>,
    );
    expect(screen.queryByText('Plan a move')).not.toBeInTheDocument();
  });
});
