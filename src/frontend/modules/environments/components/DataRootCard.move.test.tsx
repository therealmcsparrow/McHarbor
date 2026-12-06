// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PERM } from '@core/auth/permissionKeys';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { DataRootCard } from './DataRootCard';

const base = {
  environmentId: 'env-1',
  dataRoot: '/srv/old',
  graceHours: 24,
  suggestedRoot: '',
  suggestedPlatform: '',
  appliedRoot: '/srv/old',
  appliedAt: '',
  lastErrorCode: '',
  supported: true,
  reason: '',
  moveRunning: false,
};

const plans = vi.fn();
const puts = vi.fn();
const starts = vi.fn();
const sudos = vi.fn();

function serve(startRoot: string) {
  let current = startRoot;
  server.use(
    http.get('*/api/data-root/env-1/moves', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/data-root/env-1', () => HttpResponse.json({ success: true, data: { ...base, dataRoot: current } })),
    http.post('*/api/data-root/env-1/validate', () =>
      HttpResponse.json({
        success: true,
        data: {
          resolved: '/srv/new',
          ok: true,
          errors: [],
          warnings: [],
          fsType: 'ext4',
          freeBytes: 1024 ** 4,
          installKind: 'native',
        },
      }),
    ),
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudos(await request.json());
      return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-05T20:00:00Z', expiresIn: 300 } });
    }),
    http.post('*/api/data-root/env-1/moves', async ({ request }) => {
      starts(await request.json());
      current = '/srv/new';
      return HttpResponse.json({ success: true, data: { id: 'mv-1' } }, { status: 202 });
    }),
    http.put('*/api/data-root/env-1', async ({ request }) => {
      puts(await request.json());
      current = '/srv/new';
      return HttpResponse.json({ success: true, data: { ...base, dataRoot: '/srv/new' } });
    }),
    http.post('*/api/data-root/env-1/move-plan', async ({ request }) => {
      plans(await request.json());
      return HttpResponse.json({
        success: true,
        data: {
          fromRoot: '/srv/old',
          toRoot: '/srv/new',
          freeBytes: 1024 ** 4,
          sameFs: true,
          fsType: 'ext4',
          throughputBps: 1,
          warnings: null,
          items: null,
          volumes: null,
        },
      });
    }),
  );
}

async function saveNewRoot() {
  const input = await screen.findByRole('textbox', { name: 'Data root' });
  await userEvent.clear(input);
  await userEvent.type(input, '/srv/new');
  await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
}

beforeEach(() => {
  plans.mockReset();
  puts.mockReset();
  starts.mockReset();
  sudos.mockReset();
  grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.ENVIRONMENTS_MANAGE, PERM.DATA_ROOT_MOVE]);
});

const SHEET = 'Move existing data?';

describe('DataRootCard move offer', () => {
  it('opens the sheet for a changed stored root without saving it, and the plan asks about the new root', async () => {
    serve('/srv/old');
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await saveNewRoot();
    expect(await screen.findByRole('dialog', { name: SHEET })).toBeInTheDocument();
    expect(plans).toHaveBeenCalledWith({ toRoot: '/srv/new' });
    expect(puts).not.toHaveBeenCalled();
  });

  it('saves the new root once, with the grace, when everything is kept where it is', async () => {
    serve('/srv/old');
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await saveNewRoot();
    const dialog = await screen.findByRole('dialog', { name: SHEET });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Keep where it is' }));
    await waitFor(() => expect(puts).toHaveBeenCalledTimes(1));
    expect(puts).toHaveBeenCalledWith({ dataRoot: '/srv/new', graceHours: 24 });
    await waitFor(() => expect(screen.queryByRole('dialog', { name: SHEET })).toBeNull());
    expect(starts).not.toHaveBeenCalled();
  });

  it('starts the move through the moves route and never saves the root separately', async () => {
    serve('/srv/old');
    server.use(
      http.post('*/api/data-root/env-1/move-plan', async ({ request }) => {
        plans(await request.json());
        return HttpResponse.json({
          success: true,
          data: {
            fromRoot: '/srv/old',
            toRoot: '/srv/new',
            freeBytes: 1024 ** 4,
            sameFs: true,
            fsType: 'ext4',
            throughputBps: 1,
            warnings: null,
            volumes: null,
            items: [
              {
                kind: 'container',
                ref: 'c-redis',
                name: 'redis',
                oldPath: '/srv/old/redis',
                newPath: '/srv/new/redis',
                bytes: 1024,
                allocBytes: 1024,
                entries: 1,
                downtimeSeconds: 10,
                warnings: null,
                skipped: null,
                movable: true,
              },
            ],
          },
        });
      }),
    );
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await saveNewRoot();
    const dialog = await screen.findByRole('dialog', { name: SHEET });
    await userEvent.click(await within(dialog).findByRole('checkbox', { name: 'Move redis' }));
    await userEvent.click(within(dialog).getByRole('button', { name: 'Start move' }));
    const confirm = await screen.findByRole('dialog', { name: 'Move 1 workload?' });
    await userEvent.type(within(confirm).getByLabelText('Password'), 'correct horse');
    await userEvent.click(within(confirm).getByRole('button', { name: 'Start move' }));
    await waitFor(() => expect(starts).toHaveBeenCalledTimes(1));
    expect(starts).toHaveBeenCalledWith({
      toRoot: '/srv/new',
      items: [{ kind: 'container', ref: 'c-redis' }],
      graceHours: 24,
    });
    expect(puts).not.toHaveBeenCalled();
  });

  it('changes nothing when the sheet is cancelled', async () => {
    serve('/srv/old');
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await saveNewRoot();
    await screen.findByRole('dialog', { name: SHEET });
    await userEvent.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog', { name: SHEET })).toBeNull());
    expect(puts).not.toHaveBeenCalled();
    expect(starts).not.toHaveBeenCalled();
    expect(sudos).not.toHaveBeenCalled();
  });

  it('saves a first-time root directly and offers no move, because nothing lives under one', async () => {
    serve('');
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await saveNewRoot();
    await waitFor(() => expect(puts).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole('dialog', { name: SHEET })).toBeNull();
    expect(plans).not.toHaveBeenCalled();
  });
});
