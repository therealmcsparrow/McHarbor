// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18n from 'i18next';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { PERM } from '@core/auth/permissionKeys';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { DataRootMoveProgress } from './DataRootMoveProgress';

const minutesFromNow = (m: number) => new Date(Date.now() + m * 60 * 1000 + 5000).toISOString();

function item(id: string, name: string, phase: string, extra: object = {}) {
  return {
    id,
    moveId: 'mv-1',
    kind: 'stack',
    ref: id,
    name,
    oldPath: `/srv/old/${name}`,
    newPath: `/srv/new/${name}`,
    bytes: 1024 ** 3,
    phase,
    ...extra,
  };
}

function serve(items: object[], state = 'running', extra: object = {}) {
  server.use(
    http.get('*/api/data-root/env-1/moves', () =>
      HttpResponse.json({
        success: true,
        data: [
          {
            id: 'mv-1',
            environmentId: 'env-1',
            fromRoot: '/srv/old',
            toRoot: '/srv/new',
            state,
            graceHours: 24,
            createdAt: '2026-12-05T10:00:00Z',
            items,
            ...extra,
          },
        ],
      }),
    ),
  );
}

beforeEach(() => {
  grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.ENVIRONMENTS_MANAGE]);
});

describe('DataRootMoveProgress', () => {
  it('shows one row per workload with its phase', async () => {
    serve([item('a', 'web', 'copied'), item('b', 'db', 'pending'), item('c', 'cache', 'rolled_back')]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const web = (await screen.findByText('web')).closest('li') as HTMLElement;
    expect(within(web).getByText('Verifying the copy')).toBeInTheDocument();
    const db = screen.getByText('db').closest('li') as HTMLElement;
    expect(within(db).getByText('Waiting for its turn')).toBeInTheDocument();
    const cache = screen.getByText('cache').closest('li') as HTMLElement;
    expect(within(cache).getByText('Rolled back')).toBeInTheDocument();
  });

  it('counts down the 30 minute health window and the grace period', async () => {
    serve([
      item('a', 'web', 'switched', { healthUntil: minutesFromNow(30) }),
      item('b', 'db', 'grace', { deleteAfter: minutesFromNow(120) }),
    ]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    expect(await screen.findByText('Health window: 30 minutes left')).toBeInTheDocument();
    expect(screen.getByText('Old copy deleted in about 2 hours')).toBeInTheDocument();
  });

  it('puts a failed row error behind the status error button, in full', async () => {
    const message = `verify failed: ${'checksum mismatch in data/base/16384 '.repeat(8)}`.trim();
    serve([item('a', 'web', 'failed', { errorCode: 'checksum_mismatch', errorDetail: message })], 'failed');
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    await screen.findByText('web');
    expect(screen.queryByText(message)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  it.each([
    ['pending', 'Waiting for its turn'],
    ['stopping', 'Stopping and copying'],
    ['copied', 'Verifying the copy'],
    ['verified', 'Sealing the old copy'],
    ['switching', 'Switching to the new copy'],
    ['switched', 'Running from the new copy'],
    ['healthy', 'Healthy'],
    ['grace', 'Grace period'],
    ['backing_up', 'Backing up first'],
    ['deleting', 'Deleting the old copy'],
    ['done', 'Old copy deleted'],
    ['rolled_back', 'Rolled back'],
    ['kept', 'Old copy kept'],
    ['failed', 'Failed'],
  ])('labels the %s phase', async (phase, label) => {
    serve([item('a', 'web', phase)]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('web')).closest('li') as HTMLElement;
    expect(within(row).getByText(label)).toBeInTheDocument();
  });

  it('asks for a page of 20 with per_page, never limit', async () => {
    let query = '';
    server.use(
      http.get('*/api/data-root/env-1/moves', ({ request }) => {
        query = new URL(request.url).search;
        return HttpResponse.json({ success: true, data: [] });
      }),
    );
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    await waitFor(() => expect(query).not.toBe(''));
    expect(query).toContain('per_page=20');
    expect(query).not.toContain('limit');
  });

  it('shows the translated error message as the row text and the cause behind the status error', async () => {
    serve(
      [
        item('a', 'web', 'rolled_back', {
          errorCode: 'unhealthy',
          errorMessage: 'The workload did not become healthy in time.',
          errorDetail: 'container web exited 1',
        }),
      ],
      'done',
    );
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('web')).closest('li') as HTMLElement;
    expect(within(row).getByText('The workload did not become healthy in time.')).toBeInTheDocument();
    expect(screen.queryByText('container web exited 1')).not.toBeInTheDocument();
    await userEvent.click(within(row).getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('container web exited 1')).toBeInTheDocument();
  });

  it('says the move is paused, with the server message, when its requester is gone', async () => {
    const message = 'Paused: the user who started this move no longer exists.';
    serve([item('a', 'web', 'pending')], 'running', { pausedReason: 'requester_inactive', pausedMessage: message });
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  it('renders nothing when there has been no move', async () => {
    server.use(http.get('*/api/data-root/env-1/moves', () => HttpResponse.json({ success: true, data: [] })));
    const { container } = renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(container).toBeEmptyDOMElement();
  });

  it('shows what the copy stripped and warned about on the item row', async () => {
    serve([
      item('a', 'web', 'switched', { stripped: ['bin/ping'], copyWarnings: [{ code: 'trusted_xattrs_unseen' }] }),
    ]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    expect(await screen.findByText('1 file lost its capabilities or setuid bits')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Show the files' }));
    expect(screen.getByText('bin/ping')).toBeInTheDocument();
    expect(screen.getByText(/Trusted extended attributes could not be read/)).toBeInTheDocument();
  });

  it('explains the missing global environments.manage grant instead of asking for the moves', async () => {
    let asked = false;
    server.use(
      http.get('*/api/data-root/env-1/moves', () => {
        asked = true;
        return HttpResponse.json({ success: true, data: [] });
      }),
    );
    grantPermissions([PERM.ENVIRONMENTS_VIEW], { 'env-1': [PERM.ENVIRONMENTS_MANAGE] });
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    expect(
      await screen.findByText(/need the environments.manage permission, granted for all environments/),
    ).toBeInTheDocument();
    expect(asked).toBe(false);
  });
});

describe('DataRootMoveProgress delegate items', () => {
  const delegate = (phase: string, status: object, extra: object = {}) =>
    item('d', 'Compute', phase, { kind: 'plugin:addon-compute', delegate: status, oldPath: '', ...extra });

  it('shows the plugin own progress and message while it moves', async () => {
    serve([delegate('switching', { state: 'running', message: 'Copying images', progress: 40 })]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('Compute')).closest('li') as HTMLElement;
    expect(within(row).getByText('Plugin: running, 40%')).toBeInTheDocument();
    expect(within(row).getByText('Copying images')).toBeInTheDocument();
  });

  it('explains a delegate that failed and keeps its message', async () => {
    serve(
      [
        delegate(
          'failed',
          { state: 'failed', message: 'pool busy' },
          { errorCode: 'err.data_root.delegate_failed', errorMessage: '' },
        ),
      ],
      'failed',
    );
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('Compute')).closest('li') as HTMLElement;
    expect(
      within(row).getByText("The plugin's own mover refused or failed. Its data stays where it was."),
    ).toBeInTheDocument();
    expect(within(row).getByText('pool busy')).toBeInTheDocument();
  });
});

describe('DataRootMoveProgress plugin labels', () => {
  beforeAll(() => {
    i18n.addResourceBundle(
      'en',
      'vmlabels',
      { kind: { guests: 'Virtual machines' }, move: { copying: 'Copying guests' } },
      true,
      true,
    );
  });

  const plugin = (extra: object = {}) =>
    item('d', 'Compute', 'switching', {
      kind: 'plugin:addon-compute',
      oldPath: '',
      labelNs: 'vmlabels',
      labelKey: 'kind.guests',
      ...extra,
    });

  it("names a plugin item with the plugin's own kind label", async () => {
    serve([plugin(), plugin({ labelNs: 'notloaded', name: 'Other', id: 'e' })]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('Compute')).closest('li') as HTMLElement;
    expect(within(row).getByText('Virtual machines')).toBeInTheDocument();
    const fallback = screen.getByText('Other').closest('li') as HTMLElement;
    expect(within(fallback).getByText('Workload')).toBeInTheDocument();
  });

  it("translates a delegate's status message in the plugin namespace", async () => {
    serve([plugin({ delegate: { state: 'running', message: 'move.copying', progress: 10 } })]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('Compute')).closest('li') as HTMLElement;
    expect(within(row).getByText('Copying guests')).toBeInTheDocument();
    expect(within(row).queryByText('move.copying')).not.toBeInTheDocument();
  });

  it.each([
    ['environments:dataRoot.progress.title', 'Move progress'],
    ['common:actions.delete', 'Delete'],
  ])('never resolves a message naming another namespace (%s)', async (message, hostText) => {
    serve([plugin({ delegate: { state: 'running', message } })]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('Compute')).closest('li') as HTMLElement;
    expect(within(row).getByText(message)).toBeInTheDocument();
    expect(within(row).queryByText(hostText)).not.toBeInTheDocument();
  });

  it('shows a message that is not a key the bundle knows as written', async () => {
    serve([plugin({ delegate: { state: 'running', message: 'guest vm1 is running' } })]);
    renderWithProviders(<DataRootMoveProgress envId="env-1" />);
    const row = (await screen.findByText('Compute')).closest('li') as HTMLElement;
    expect(within(row).getByText('guest vm1 is running')).toBeInTheDocument();
  });
});
