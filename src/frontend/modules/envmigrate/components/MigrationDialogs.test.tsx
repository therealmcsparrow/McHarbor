// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { describeDestructiveDialog } from '../../../test/destructive';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { Migration } from '../hooks/useEnvMigrate';
import {
  CancelMigrationDialog,
  CommitContainersDialog,
  CommitVolumesDialog,
  RetireDialog,
  RollbackItemDialog,
} from './MigrationDialogs';

const item = {
  id: 'i1',
  kind: 'stack' as const,
  ref: 'web',
  groupKey: 'web',
  status: 'done',
  bytesTotal: 0,
  bytesDone: 0,
  srcFiles: 0,
  dstFiles: 0,
  verify: {},
};

const migration: Migration = {
  id: 'm1',
  sourceEnv: 'old',
  targetEnv: 'new',
  mode: 'per_stack',
  status: 'done',
  autoRollback: true,
  deepVerify: false,
  createdAt: '',
  items: [item],
  plan: {
    sourceEnv: 'old',
    targetEnv: 'new',
    sourceName: 'Old host',
    targetName: 'New host',
    mode: 'per_stack',
    route: 'direct_agent',
    copyAvailable: true,
    stacks: [],
    containers: [],
    secrets: [],
    folders: [],
    notMoved: [],
    findings: [],
    totalBytes: 0,
    throughputBps: 0,
  },
};

describeDestructiveDialog({
  name: 'CancelMigrationDialog',
  method: 'post',
  path: '*/api/envmigrate/m1/cancel',
  permission: 'environments.migrate',
  confirmLabel: 'Cancel move',
  body: { confirm: true },
  render: ({ onOpenChange, onSuccess }) => (
    <CancelMigrationDialog migration={migration} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'RollbackItemDialog',
  method: 'post',
  path: '*/api/envmigrate/m1/items/i1/rollback',
  permission: 'environments.migrate',
  confirmLabel: 'Roll back',
  body: { confirm: true },
  render: ({ onOpenChange, onSuccess }) => (
    <RollbackItemDialog migration={migration} item={item} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'CommitContainersDialog',
  method: 'post',
  path: '*/api/envmigrate/m1/commit/containers',
  permission: 'environments.migrate',
  confirmLabel: 'Remove old containers',
  body: { confirm: true },
  render: ({ onOpenChange, onSuccess }) => (
    <CommitContainersDialog migration={migration} open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describe('RetireDialog', () => {
  const merged = vi.fn();

  beforeEach(() => {
    merged.mockReset();
    grantPermissions(['environments.manage', 'instance_backup.manage']);
    server.use(
      http.post('*/api/environments/new/merge', async ({ request }) => {
        merged(await request.json());
        return HttpResponse.json({ success: true, data: {} });
      }),
      http.post('*/api/envmigrate/m1/backup', () => HttpResponse.json({ success: true, data: {} })),
    );
  });

  const committed = { ...migration, committedContainers: '2026-12-19T00:00:00Z' };

  it('checks readiness on the server before the merge, and merges old into new', async () => {
    server.use(
      http.post('*/api/envmigrate/m1/retire-check', () => HttpResponse.json({ success: true, data: { ready: true } })),
    );
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    renderWithProviders(<RetireDialog migration={committed} open onOpenChange={onOpenChange} />);
    await user.type(screen.getByLabelText('Environment name'), 'Old host');
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Retire Old host' }));
    await waitFor(() => expect(merged).toHaveBeenCalledWith({ sourceId: 'old' }));
  });

  it('keeps the dialog open with the server reason and never merges when the check refuses', async () => {
    const reason = 'The old environment cannot be retired yet: api did not move (rolled back or failed)';
    server.use(
      http.post('*/api/envmigrate/m1/retire-check', () =>
        HttpResponse.json({ success: false, error: reason, code: 'err.envmigrate.retire_blocked' }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    renderWithProviders(<RetireDialog migration={committed} open onOpenChange={onOpenChange} />);
    await user.type(screen.getByLabelText('Environment name'), 'Old host');
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Retire Old host' }));
    expect(await screen.findByText(reason)).toBeInTheDocument();
    expect(merged).not.toHaveBeenCalled();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });

  it('refuses to confirm while a stack ended rolled back', async () => {
    const stuck = { ...committed, items: [{ ...item, ref: 'api', status: 'rolled_back' }] };
    const user = userEvent.setup();
    renderWithProviders(<RetireDialog migration={stuck} open onOpenChange={vi.fn()} />);
    await user.type(screen.getByLabelText('Environment name'), 'Old host');
    expect(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Retire Old host' })).toBeDisabled();
    expect(screen.getByText(/api did not move/)).toBeInTheDocument();
  });
});

describe('CommitVolumesDialog', () => {
  const calls = vi.fn();

  beforeEach(() => {
    calls.mockReset();
    grantPermissions(['environments.migrate']);
    server.use(
      http.post('*/api/envmigrate/m1/commit/volumes', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({ success: true, data: { removed: 1 } });
      }),
    );
  });

  function mount() {
    const onOpenChange = vi.fn();
    const onSuccess = vi.fn();
    renderWithProviders(
      <CommitVolumesDialog migration={migration} open onOpenChange={onOpenChange} onSuccess={onSuccess} />,
    );
    return { onOpenChange, onSuccess };
  }

  const confirm = async () =>
    within(await screen.findByRole('dialog')).getByRole('button', { name: 'Remove old volumes' });

  it('sends nothing when cancelled', async () => {
    const user = userEvent.setup();
    const { onOpenChange } = mount();
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Cancel' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(calls).not.toHaveBeenCalled();
  });

  it('stays disabled until the source name is typed, then sends it once', async () => {
    const user = userEvent.setup();
    const { onOpenChange, onSuccess } = mount();
    expect(await confirm()).toBeDisabled();
    await user.type(screen.getByLabelText('Environment name'), 'Old hos');
    expect(await confirm()).toBeDisabled();
    await user.type(screen.getByLabelText('Environment name'), 't');
    await user.click(await confirm());
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(calls).toHaveBeenCalledTimes(1);
    expect(calls).toHaveBeenCalledWith({ confirmName: 'Old host' });
    expect(onSuccess).toHaveBeenCalledTimes(1);
  });

  it('renders the confirm disabled, naming environments.migrate, when it is missing', async () => {
    grantPermissions([]);
    const user = userEvent.setup();
    mount();
    await user.type(screen.getByLabelText('Environment name'), 'Old host');
    const button = await confirm();
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the environments.migrate permission')).not.toHaveLength(0);
    expect(calls).not.toHaveBeenCalled();
  });

  it('keeps the dialog open and shows the server message when the request fails', async () => {
    const message = 'volume web_data is in use by 2 containers';
    server.use(
      http.post('*/api/envmigrate/m1/commit/volumes', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.conflict' }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    const { onOpenChange, onSuccess } = mount();
    await user.type(screen.getByLabelText('Environment name'), 'Old host');
    await user.click(await confirm());
    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});
