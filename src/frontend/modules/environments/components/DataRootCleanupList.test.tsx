// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18n from 'i18next';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { PERM } from '@core/auth/permissionKeys';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { DataRootCleanupList } from './DataRootCleanupList';

const GiB = 1024 ** 3;
const inTwoHours = () => new Date(Date.now() + 2 * 60 * 60 * 1000).toISOString();

const move = {
  id: 'mv-1',
  environmentId: 'env-1',
  fromRoot: '/srv/old',
  toRoot: '/srv/new',
  state: 'done',
  graceHours: 24,
  createdAt: '2026-12-05T10:00:00Z',
  items: [
    {
      id: 'it-web',
      moveId: 'mv-1',
      kind: 'stack',
      ref: 'st-web',
      name: 'web',
      oldPath: '/srv/old/web',
      newPath: '/srv/new/web',
      bytes: 4 * GiB,
      phase: 'grace',
      deleteAfter: inTwoHours(),
    },
    {
      id: 'it-redis',
      moveId: 'mv-1',
      kind: 'container',
      ref: 'c-redis',
      name: 'redis',
      oldPath: '/srv/old/redis',
      newPath: '/srv/new/redis',
      bytes: 1 * GiB,
      phase: 'kept',
    },
    {
      id: 'it-gone',
      moveId: 'mv-1',
      kind: 'container',
      ref: 'c-gone',
      name: 'gone',
      oldPath: '/srv/old/gone',
      newPath: '/srv/new/gone',
      bytes: GiB,
      phase: 'done',
    },
  ],
};

const copies = move.items.filter((item) => item.phase !== 'done');

const sudos = vi.fn();
const deletes = vi.fn();
const keeps = vi.fn();

const oldCopyPages = vi.fn();

function serveMoves(list: object[] = copies) {
  server.use(
    http.get('*/api/data-root/env-1/old-copies', ({ request }) => {
      oldCopyPages(new URL(request.url).searchParams.get('page'));
      return HttpResponse.json({ success: true, data: list });
    }),
  );
}

function answerDelete(response: () => Response | Promise<Response>) {
  server.use(
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudos(await request.json());
      return HttpResponse.json({
        success: true,
        data: { expiresAt: '2026-12-05T20:00:00Z', expiresIn: 300 },
      });
    }),
    http.post('*/api/data-root/env-1/moves/mv-1/items/it-web/delete-now', async () => {
      deletes();
      return response();
    }),
  );
}

async function openDelete() {
  await userEvent.click(await screen.findByRole('button', { name: 'Delete the old copy of web now' }));
  return screen.findByRole('dialog', { name: 'Delete the old copy of web?' });
}

async function confirm(dialog: HTMLElement) {
  await userEvent.type(within(dialog).getByLabelText('Password'), 'correct horse');
  return within(dialog).getByRole('button', { name: 'Delete now' });
}

beforeEach(() => {
  sudos.mockReset();
  deletes.mockReset();
  keeps.mockReset();
  oldCopyPages.mockReset();
  grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.ENVIRONMENTS_MANAGE, PERM.DATA_ROOT_MOVE]);
  serveMoves();
  answerDelete(() => HttpResponse.json({ success: true, data: {} }));
  server.use(
    http.post('*/api/data-root/env-1/moves/mv-1/items/it-web/keep', async () => {
      keeps();
      return HttpResponse.json({ success: true, data: {} });
    }),
  );
});

describe('DataRootCleanupList', () => {
  beforeAll(() => {
    i18n.addResourceBundle('en', 'computelabels', { kind: { compute: 'Compute (VMs and containers)' } }, true, true);
  });

  it('names each old copy by what it is, a plugin workload in its own namespace', async () => {
    serveMoves([
      ...copies,
      {
        ...move.items[0],
        id: 'it-compute',
        kind: 'plugin:addon-compute',
        name: 'compute',
        labelNs: 'computelabels',
        labelKey: 'kind.compute',
      },
      {
        ...move.items[0],
        id: 'it-other',
        kind: 'plugin:addon-other',
        name: 'other',
        labelNs: 'notloaded',
        labelKey: 'kind.x',
      },
    ]);
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    const row = async (name: string) => (await screen.findByText(name)).closest('li') as HTMLElement;
    expect(within(await row('web')).getByText('Stack')).toBeInTheDocument();
    expect(within(await row('redis')).getByText('Container')).toBeInTheDocument();
    expect(within(await row('compute')).getByText('Compute (VMs and containers)')).toBeInTheDocument();
    expect(within(await row('other')).getByText('Workload')).toBeInTheDocument();
  });

  it('lists the old copies that still exist, with size and grace remaining', async () => {
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('web')).toBeInTheDocument();
    expect(screen.getByText('4 GB')).toBeInTheDocument();
    expect(screen.getByText('Deleted in about 2 hours')).toBeInTheDocument();
    expect(screen.getByText('redis')).toBeInTheDocument();
    expect(screen.getByText('Kept. It is never deleted automatically.')).toBeInTheDocument();
    expect(screen.queryByText('gone')).not.toBeInTheDocument();
  });

  it('keeps the dialog open on a refused delete, shows the gate message and reloads the kept item', async () => {
    let loads = 0;
    server.use(
      http.get('*/api/data-root/env-1/old-copies', () => {
        loads += 1;
        return HttpResponse.json({ success: true, data: copies });
      }),
    );
    answerDelete(() =>
      HttpResponse.json(
        {
          success: false,
          error: 'The old copy changed after the move, so it was kept.',
          code: 'err.data_root.old_copy_changed',
          data: { ...move.items[0], phase: 'kept', errorCode: 'old_copy_changed' },
        },
        { status: 409 },
      ),
    );
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    const dialog = await openDelete();
    await userEvent.click(await confirm(dialog));
    expect(await within(dialog).findByText('The old copy changed after the move, so it was kept.')).toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Delete the old copy of web?' })).toBeInTheDocument();
    await waitFor(() => expect(loads).toBe(2));
  });

  it('shows why a copy was kept, with the cause behind the status error', async () => {
    serveMoves([
      {
        ...move.items[1],
        errorCode: 'backup_failed',
        errorMessage: 'The backup before deleting failed, so the old copy was kept.',
        errorDetail: 'backup run r1: exit status 2',
      },
    ]);
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('The backup before deleting failed, so the old copy was kept.')).toBeInTheDocument();
    expect(screen.queryByText('backup run r1: exit status 2')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('backup run r1: exit status 2')).toBeInTheDocument();
  });

  it('shows the server message when the moves cannot be loaded', async () => {
    server.use(
      http.get('*/api/data-root/env-1/old-copies', () =>
        HttpResponse.json({ success: false, error: 'moves table is locked' }, { status: 500 }),
      ),
    );
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('moves table is locked')).toBeInTheDocument();
  });

  it('keeps an old copy with one request and no confirmation', async () => {
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    await userEvent.click(await screen.findByRole('button', { name: 'Keep the old copy of web' }));
    await waitFor(() => expect(keeps).toHaveBeenCalledTimes(1));
    expect(sudos).not.toHaveBeenCalled();
  });

  it('lists a failed item that still holds an old copy and lets it be deleted', async () => {
    serveMoves([
      { ...move.items[0], phase: 'failed', errorCode: 'health_failed', errorMessage: 'It never became healthy.' },
    ]);
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('It never became healthy.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete the old copy of web now' })).toBeEnabled();
  });

  it('reads old-copies a page at a time and appends the next page on request', async () => {
    const full = Array.from({ length: 20 }, (_, i) => ({
      ...move.items[1],
      id: `it-${i}`,
      name: `svc-${i}`,
    }));
    server.use(
      http.get('*/api/data-root/env-1/old-copies', ({ request }) => {
        const page = new URL(request.url).searchParams.get('page');
        oldCopyPages(page);
        return HttpResponse.json({
          success: true,
          data: page === '2' ? [{ ...move.items[1], id: 'it-last', name: 'svc-last' }] : full,
        });
      }),
    );
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('svc-0')).toBeInTheDocument();
    expect(screen.queryByText('svc-last')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Show more old copies' }));
    expect(await screen.findByText('svc-last')).toBeInTheDocument();
    expect(oldCopyPages).toHaveBeenCalledWith('2');
    expect(screen.queryByRole('button', { name: 'Show more old copies' })).not.toBeInTheDocument();
  });

  it('shows a copy whose delete is running as deleting, with no actions', async () => {
    serveMoves([{ ...move.items[0], phase: 'deleting' }]);
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('Deleting the old copy')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete the old copy of web now' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Keep the old copy of web' })).not.toBeInTheDocument();
  });

  it('polls while a delete is running and drops the row once the old copy is gone', async () => {
    let loads = 0;
    server.use(
      http.get('*/api/data-root/env-1/old-copies', () => {
        loads += 1;
        return HttpResponse.json({ success: true, data: loads === 1 ? [{ ...move.items[0], phase: 'deleting' }] : [] });
      }),
    );
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('Deleting the old copy')).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByText('web')).not.toBeInTheDocument(), { timeout: 6000 });
    expect(loads).toBeGreaterThanOrEqual(2);
  }, 10_000);

  it('counts the stripped files, lists them on request and explains why', async () => {
    serveMoves([
      {
        ...move.items[0],
        stripped: ['bin/ping', 'bin/su'],
        copyWarnings: [{ code: 'trusted_xattrs_unseen' }],
      },
    ]);
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(await screen.findByText('2 files lost their capabilities or setuid bits')).toBeInTheDocument();
    expect(screen.queryByText('bin/ping')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Show the files' }));
    expect(screen.getByText('bin/ping')).toBeInTheDocument();
    expect(screen.getByText('bin/su')).toBeInTheDocument();
    expect(screen.getByText(/Capabilities and setuid bits are removed on move/)).toBeInTheDocument();
    expect(screen.getByText(/Trusted extended attributes could not be read/)).toBeInTheDocument();
  });

  it('explains the missing global environments.manage grant and requests nothing', async () => {
    grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.DATA_ROOT_MOVE], { 'env-1': [PERM.ENVIRONMENTS_MANAGE] });
    renderWithProviders(<DataRootCleanupList envId="env-1" />);
    expect(
      await screen.findByText(/need the environments.manage permission, granted for all environments/),
    ).toBeInTheDocument();
    expect(oldCopyPages).not.toHaveBeenCalled();
  });

  describe('delete now', () => {
    it('sends nothing until the dialog is confirmed', async () => {
      renderWithProviders(<DataRootCleanupList envId="env-1" />);
      const dialog = await openDelete();
      expect(deletes).not.toHaveBeenCalled();
      expect(sudos).not.toHaveBeenCalled();
      await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
      expect(deletes).not.toHaveBeenCalled();
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    });

    it('opens the step-up window and deletes once, then closes', async () => {
      renderWithProviders(<DataRootCleanupList envId="env-1" />);
      const dialog = await openDelete();
      await userEvent.click(await confirm(dialog));
      await waitFor(() => expect(deletes).toHaveBeenCalledTimes(1));
      expect(sudos).toHaveBeenCalledWith(
        expect.objectContaining({ scope: 'data_root.move', password: 'correct horse' }),
      );
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    });

    it('renders disabled, naming data_root.move, when the permission is missing', async () => {
      grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.ENVIRONMENTS_MANAGE]);
      renderWithProviders(<DataRootCleanupList envId="env-1" />);
      const button = await screen.findByRole('button', { name: 'Delete the old copy of web now' });
      expect(button).toBeDisabled();
      await userEvent.click(button);
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
      await userEvent.hover(button.parentElement as HTMLElement);
      expect(await screen.findAllByText('Requires the data_root.move permission')).not.toHaveLength(0);
      expect(deletes).not.toHaveBeenCalled();
    });

    it('keeps the dialog open and shows the server message intact when it is refused', async () => {
      const message = 'in_use: container db-1 still binds /srv/old/web/data and 2 other paths';
      answerDelete(() => HttpResponse.json({ success: false, error: message, code: 'err.conflict' }, { status: 409 }));
      renderWithProviders(<DataRootCleanupList envId="env-1" />);
      const dialog = await openDelete();
      await userEvent.click(await confirm(dialog));
      expect(await screen.findByText(message)).toBeInTheDocument();
      expect(screen.getByRole('dialog', { name: 'Delete the old copy of web?' })).toBeInTheDocument();
      expect(within(dialog).getByRole('button', { name: 'Delete now' })).toBeEnabled();
    });

    it('sends one request on a double click while the response is held open', async () => {
      let release: () => void = () => undefined;
      const held = new Promise<void>((resolve) => {
        release = resolve;
      });
      answerDelete(async () => {
        await held;
        return HttpResponse.json({ success: true, data: {} });
      });
      renderWithProviders(<DataRootCleanupList envId="env-1" />);
      const dialog = await openDelete();
      const button = await confirm(dialog);
      await userEvent.dblClick(button);
      await userEvent.click(button);
      release();
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
      expect(deletes).toHaveBeenCalledTimes(1);
    });

    it('treats 202 as started: closes the dialog and the reloaded row shows deleting', async () => {
      let started = false;
      server.use(
        http.get('*/api/data-root/env-1/old-copies', () =>
          HttpResponse.json({
            success: true,
            data: started ? [{ ...move.items[0], phase: 'deleting' }, move.items[1]] : copies,
          }),
        ),
      );
      answerDelete(() => {
        started = true;
        return HttpResponse.json({ success: true, data: { ...move.items[0], phase: 'deleting' } }, { status: 202 });
      });
      renderWithProviders(<DataRootCleanupList envId="env-1" />);
      const dialog = await openDelete();
      await userEvent.click(await confirm(dialog));
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
      expect(await screen.findByText('Deleting the old copy')).toBeInTheDocument();
    });

    it('treats 409 while that delete is already running as started, not as a failure', async () => {
      answerDelete(() =>
        HttpResponse.json(
          {
            success: false,
            error: 'A delete of this old copy is already running',
            code: 'err.conflict',
            data: { ...move.items[0], phase: 'deleting' },
          },
          { status: 409 },
        ),
      );
      renderWithProviders(<DataRootCleanupList envId="env-1" />);
      const dialog = await openDelete();
      await userEvent.click(await confirm(dialog));
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
      expect(screen.queryByText('A delete of this old copy is already running')).not.toBeInTheDocument();
    });
  });
});
