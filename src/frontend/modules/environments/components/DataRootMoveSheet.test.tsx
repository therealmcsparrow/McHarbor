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
import { DataRootMoveSheet } from './DataRootMoveSheet';

const GiB = 1024 ** 3;

const plan = {
  environmentId: 'env-1',
  requiredBytes: 0,
  spaceOk: true,
  downtimeSeconds: 360,
  allocations: [],
  fromRoot: '/srv/old',
  toRoot: '/srv/new',
  freeBytes: 100 * GiB,
  sameFs: true,
  fsType: 'ext4',
  throughputBps: 100 * 1024 ** 2,
  warnings: null,
  items: [
    {
      kind: 'stack',
      ref: 'st-web',
      name: 'web',
      oldPath: '/srv/old/web',
      newPath: '/srv/new/web',
      bytes: 4 * GiB,
      allocBytes: 4 * GiB,
      entries: 120,
      downtimeSeconds: 300,
      warnings: [{ code: 'network_filesystem' }],
      skipped: ['data/run/app.sock', 'data/run/app.pipe'],
      movable: true,
    },
    {
      kind: 'container',
      ref: 'c-redis',
      name: 'redis',
      oldPath: '/srv/old/redis',
      newPath: '/srv/new/redis',
      bytes: 1 * GiB,
      allocBytes: 1 * GiB,
      entries: 10,
      downtimeSeconds: 60,
      warnings: null,
      skipped: null,
      movable: true,
    },
    {
      kind: 'container',
      ref: 'c-legacy',
      name: 'legacy',
      oldPath: '/srv/old/legacy',
      newPath: '/srv/new/legacy',
      bytes: 2 * GiB,
      allocBytes: 2 * GiB,
      entries: 5,
      downtimeSeconds: 0,
      warnings: null,
      skipped: null,
      movable: false,
      notMovable: 'compose_project',
    },
  ],
  volumes: [{ name: 'pgdata', workload: 'db' }],
};

const sudos = vi.fn();
const starts = vi.fn();
const plans = vi.fn();

function servePlan(override: object = {}) {
  server.use(
    http.post('*/api/data-root/env-1/move-plan', async ({ request }) => {
      plans(await request.json());
      return HttpResponse.json({ success: true, data: { ...plan, ...override } });
    }),
  );
}

function answerStart(response: () => Response | Promise<Response>) {
  server.use(
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudos(await request.json());
      return HttpResponse.json({
        success: true,
        data: { expiresAt: '2026-12-05T20:00:00Z', expiresIn: 300 },
      });
    }),
    http.post('*/api/data-root/env-1/moves', async ({ request }) => {
      starts(await request.json());
      return response();
    }),
  );
}

function mount() {
  const onOpenChange = vi.fn();
  renderWithProviders(
    <DataRootMoveSheet envId="env-1" toRoot="/srv/new" graceHours={24} open onOpenChange={onOpenChange} />,
  );
  return { onOpenChange };
}

function sheet() {
  return screen.findByRole('dialog', { name: 'Move existing data?' });
}

async function tick(name: string) {
  await userEvent.click(await screen.findByRole('checkbox', { name: `Move ${name}` }));
}

async function openConfirm() {
  const dialog = await sheet();
  await userEvent.click(within(dialog).getByRole('button', { name: 'Start move' }));
  return screen.findByRole('dialog', { name: 'Move 1 workload?' });
}

async function fillStepUp(dialog: HTMLElement) {
  await userEvent.type(within(dialog).getByLabelText('Password'), 'correct horse');
}

beforeEach(() => {
  sudos.mockReset();
  starts.mockReset();
  plans.mockReset();
  grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.ENVIRONMENTS_MANAGE, PERM.DATA_ROOT_MOVE]);
  servePlan();
  answerStart(() => HttpResponse.json({ success: true, data: { id: 'mv-1' } }, { status: 202 }));
});

describe('DataRootMoveSheet', () => {
  it('asks the server to plan the move to the new root', async () => {
    mount();
    await sheet();
    await screen.findByText('web');
    expect(plans).toHaveBeenCalledWith({ toRoot: '/srv/new' });
  });

  it('lists every workload unticked, with size, paths and downtime, and keeps Start off', async () => {
    mount();
    const dialog = await sheet();
    await within(dialog).findByText('web');
    expect(within(dialog).getByRole('checkbox', { name: 'Move web' })).not.toBeChecked();
    expect(within(dialog).getByRole('checkbox', { name: 'Move redis' })).not.toBeChecked();
    expect(within(dialog).getByText('4 GB')).toBeInTheDocument();
    expect(within(dialog).getByText('/srv/old/web')).toBeInTheDocument();
    expect(within(dialog).getByText('About 5 minutes')).toBeInTheDocument();
    expect(within(dialog).getByText('2 special files (devices, sockets or pipes) are skipped')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Start move' })).toBeDisabled();
    expect(within(dialog).getByRole('button', { name: 'Keep where it is' })).toBeEnabled();
  });

  it('labels every plan warning code instead of the generic check failure', async () => {
    servePlan({
      warnings: [{ code: 'cross_filesystem' }, { code: 'throughput_unmeasured' }, { code: 'skipped_entries' }],
    });
    mount();
    const dialog = await sheet();
    expect(await within(dialog).findByText('Different filesystem')).toBeInTheDocument();
    expect(within(dialog).getByText('Copy speed not measured')).toBeInTheDocument();
    expect(within(dialog).getByText('Special files are skipped')).toBeInTheDocument();
    expect(within(dialog).queryByText('Check failed')).not.toBeInTheDocument();
  });

  it('shows the cross-filesystem notice once when both the plan and its warning report it', async () => {
    servePlan({ sameFs: false, warnings: [{ code: 'cross_filesystem' }] });
    mount();
    const dialog = await sheet();
    expect(await within(dialog).findAllByText('Different filesystem')).toHaveLength(1);
    const sentence = within(dialog).getByText(/every file is copied instead of renamed/);
    const title = within(dialog).getByText('Different filesystem');
    expect(sentence.closest('[role="alert"]')).toBe(title.closest('[role="alert"]'));
  });

  it('shows why a workload cannot move and which named volumes stay in Docker', async () => {
    mount();
    const dialog = await sheet();
    await within(dialog).findByText('legacy');
    expect(within(dialog).getByRole('checkbox', { name: 'Move legacy' })).toBeDisabled();
    expect(within(dialog).getByText(/Started by Docker Compose outside McHarbor/)).toBeInTheDocument();
    expect(within(dialog).getByText('Named volumes stay where they are')).toBeInTheDocument();
    expect(within(dialog).getByText('pgdata (db)')).toBeInTheDocument();
  });

  it('refuses a selection that needs more than free space divided by 1.2', async () => {
    servePlan({ freeBytes: 4.5 * GiB });
    mount();
    const dialog = await sheet();
    await tick('web');
    expect(await within(dialog).findByText(/Not enough space on the new root/)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Start move' })).toBeDisabled();
  });

  it('shows the plan failure with the server message and a retry', async () => {
    server.use(
      http.post('*/api/data-root/env-1/move-plan', () =>
        HttpResponse.json(
          {
            success: false,
            error: 'The agent does not have /srv/new mounted',
            code: 'err.data_root.not_mounted',
          },
          { status: 409 },
        ),
      ),
    );
    mount();
    expect(await screen.findByText('The agent does not have /srv/new mounted')).toBeInTheDocument();
  });

  it('shows the empty state when nothing needs to move', async () => {
    servePlan({ items: null, volumes: null });
    mount();
    expect(await screen.findByText('Nothing stored under the old data root needs to move.')).toBeInTheDocument();
  });

  describe('Start move', () => {
    it('saves the root and starts no move when Keep where it is is chosen', async () => {
      const puts = vi.fn();
      server.use(
        http.put('*/api/data-root/env-1', async ({ request }) => {
          puts(await request.json());
          return HttpResponse.json({ success: true, data: {} });
        }),
      );
      const { onOpenChange } = mount();
      const dialog = await sheet();
      await within(dialog).findByText('web');
      await userEvent.click(within(dialog).getByRole('button', { name: 'Keep where it is' }));
      await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
      expect(puts).toHaveBeenCalledWith({ dataRoot: '/srv/new', graceHours: 24 });
      expect(sudos).not.toHaveBeenCalled();
      expect(starts).not.toHaveBeenCalled();
    });

    it('names the downtime and the rollback data loss, and sends nothing until confirmed', async () => {
      mount();
      await tick('web');
      const confirm = await openConfirm();
      expect(within(confirm).getByText(/about 5 minutes of downtime in total/)).toBeInTheDocument();
      expect(
        within(confirm).getByText(/everything it wrote to the new copy during the 30-minute health window is lost/),
      ).toBeInTheDocument();
      await fillStepUp(confirm);
      await userEvent.click(within(confirm).getByRole('button', { name: 'Cancel' }));
      expect(sudos).not.toHaveBeenCalled();
      expect(starts).not.toHaveBeenCalled();
    });

    it('keeps the confirm off until a password or code is entered', async () => {
      mount();
      await tick('redis');
      const confirm = await openConfirm();
      expect(within(confirm).getByRole('button', { name: 'Start move' })).toBeDisabled();
      await fillStepUp(confirm);
      expect(within(confirm).getByRole('button', { name: 'Start move' })).toBeEnabled();
    });

    it('opens the step-up window for data_root.move, then posts the ticked workloads, and closes', async () => {
      const { onOpenChange } = mount();
      await tick('web');
      const confirm = await openConfirm();
      await fillStepUp(confirm);
      await userEvent.click(within(confirm).getByRole('button', { name: 'Start move' }));
      await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
      expect(sudos).toHaveBeenCalledWith({ scope: 'data_root.move', password: 'correct horse' });
      expect(starts).toHaveBeenCalledTimes(1);
      expect(starts).toHaveBeenCalledWith({
        toRoot: '/srv/new',
        items: [{ kind: 'stack', ref: 'st-web' }],
        graceHours: 24,
      });
    });

    it('renders Start move disabled, naming data_root.move, when the key is missing', async () => {
      grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.ENVIRONMENTS_MANAGE]);
      mount();
      const dialog = await sheet();
      await within(dialog).findByText('web');
      await tick('web');
      const button = within(dialog).getByRole('button', { name: 'Start move' });
      expect(button).toBeDisabled();
      await userEvent.click(button);
      expect(screen.queryByRole('dialog', { name: 'Move 1 workload?' })).not.toBeInTheDocument();
      expect(sudos).not.toHaveBeenCalled();
      expect(starts).not.toHaveBeenCalled();
      await userEvent.hover(button.parentElement as HTMLElement);
      expect(await screen.findAllByText('Requires the data_root.move permission')).not.toHaveLength(0);
    });

    it('keeps the dialog open and shows the server message when the move is refused', async () => {
      const message = 'A move is already running on this environment';
      answerStart(() =>
        HttpResponse.json({ success: false, error: message, code: 'err.data_root.move_running' }, { status: 409 }),
      );
      const { onOpenChange } = mount();
      await tick('web');
      const confirm = await openConfirm();
      await fillStepUp(confirm);
      await userEvent.click(within(confirm).getByRole('button', { name: 'Start move' }));
      expect(await within(confirm).findByText(message)).toBeInTheDocument();
      expect(onOpenChange).not.toHaveBeenCalledWith(false);
      expect(within(confirm).getByRole('button', { name: 'Start move' })).toBeEnabled();
    });

    it('shows a refused password with the server message and never posts the move', async () => {
      const message = 'The password is incorrect';
      server.use(
        http.post('*/api/auth/sudo', () =>
          HttpResponse.json({ success: false, error: message, code: 'err.auth.invalid_credentials' }, { status: 401 }),
        ),
      );
      mount();
      await tick('web');
      const confirm = await openConfirm();
      await fillStepUp(confirm);
      await userEvent.click(within(confirm).getByRole('button', { name: 'Start move' }));
      expect(await within(confirm).findByText(message)).toBeInTheDocument();
      expect(starts).not.toHaveBeenCalled();
    });

    it('sends one request on a double click while the response is held open', async () => {
      let release: () => void = () => undefined;
      const held = new Promise<void>((resolve) => {
        release = resolve;
      });
      answerStart(async () => {
        await held;
        return HttpResponse.json({ success: true, data: { id: 'mv-1' } }, { status: 202 });
      });
      const { onOpenChange } = mount();
      await tick('web');
      const confirm = await openConfirm();
      await fillStepUp(confirm);
      const button = within(confirm).getByRole('button', { name: 'Start move' });
      await userEvent.dblClick(button);
      await userEvent.click(button);
      release();
      await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
      expect(sudos).toHaveBeenCalledTimes(1);
      expect(starts).toHaveBeenCalledTimes(1);
    });
  });
});

describe('DataRootMoveSheet plugin participants', () => {
  const pluginItem = {
    kind: 'plugin:addon-podman',
    ref: 'pod:web',
    name: 'web-pod',
    folder: '',
    oldPath: '/srv/old/web/app',
    newPath: '',
    paths: ['/srv/old/web/app'],
    bytes: 0,
    allocBytes: 0,
    entries: 0,
    downtimeSeconds: 0,
    warnings: null,
    skipped: null,
    movable: true,
    labelNs: 'podmanlabels',
    labelKey: 'kind.pod',
  };

  beforeAll(() => {
    i18n.addResourceBundle('en', 'podmanlabels', { kind: { pod: 'Podman pod' } }, true, true);
  });

  it('names a plugin workload in the plugin namespace and falls back to the generic label', async () => {
    servePlan({
      items: [pluginItem, { ...pluginItem, ref: 'pod:db', name: 'db-pod', labelNs: 'notloaded', labelKey: 'kind.pod' }],
    });
    mount();
    const labelled = (await screen.findByText('web-pod')).closest('li') as HTMLElement;
    expect(within(labelled).getByText('Podman pod')).toBeInTheDocument();
    const fallback = screen.getByText('db-pod').closest('li') as HTMLElement;
    expect(within(fallback).getByText('Workload')).toBeInTheDocument();
  });

  it('shows a delegate item as moved by its plugin, with no size, path or downtime', async () => {
    servePlan({
      items: [
        {
          ...pluginItem,
          kind: 'plugin:addon-compute',
          ref: 'compute',
          name: 'Compute',
          delegate: true,
          oldPath: '',
          paths: null,
        },
      ],
    });
    mount();
    const row = (await screen.findByText('Compute')).closest('li') as HTMLElement;
    expect(within(row).getByText('The plugin moves its own data, then reports how it went.')).toBeInTheDocument();
    expect(within(row).queryByText('Size')).not.toBeInTheDocument();
    expect(within(row).queryByText('Downtime')).not.toBeInTheDocument();
    expect(within(row).getByRole('checkbox', { name: 'Move Compute' })).toBeEnabled();
  });

  it('labels a pod whose spec is unknown as not movable', async () => {
    servePlan({ items: [{ ...pluginItem, movable: false, notMovable: 'pod_spec_unknown' }] });
    mount();
    const row = (await screen.findByText('web-pod')).closest('li') as HTMLElement;
    expect(
      within(row).getByText(/It was not created from kube YAML that the Podman plugin still holds/),
    ).toBeInTheDocument();
    expect(within(row).getByRole('checkbox', { name: 'Move web-pod' })).toBeDisabled();
  });

  it('lists a participant the plan could not reach, with why, and still plans the rest', async () => {
    servePlan({
      unavailable: [
        { kind: 'plugin:addon-podman', reason: 'participant_forbidden', labelNs: 'podmanlabels', labelKey: 'kind.pod' },
        { kind: 'plugin:addon-compute', reason: 'participant_unavailable' },
        { kind: 'plugin:addon-other', reason: 'something_new' },
      ],
    });
    mount();
    const alert = (await screen.findByText('Some plugins could not list their workloads')).closest(
      '[role="alert"]',
    ) as HTMLElement;
    expect(
      within(alert).getByText(/Podman pod: your account lacks the plugin's own permission to list its workloads/),
    ).toBeInTheDocument();
    expect(within(alert).getByText(/addon-compute: the plugin did not answer/)).toBeInTheDocument();
    expect(within(alert).getByText(/addon-other: the plugin did not answer/)).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: 'Move web' })).toBeInTheDocument();
  });
});
