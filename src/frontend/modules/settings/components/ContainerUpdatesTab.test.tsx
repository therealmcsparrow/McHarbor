// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ContainerUpdatesTab } from './ContainerUpdatesTab';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const policy = {
  id: 'p1',
  name: 'nightly',
  containerMatch: '*',
  imageMatch: '*',
  schedule: '0 3 * * *',
  strategy: 'latest',
  autoRestart: true,
  enabled: true,
  lastRunAt: '',
  lastRunStatus: '',
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
  minImageAgeHours: 0,
  scanGate: 'off',
};

async function openDelete() {
  const user = userEvent.setup();
  renderWithProviders(<ContainerUpdatesTab />);
  await screen.findByText('nightly');
  await user.click(screen.getByRole('button', { name: 'Delete' }));
  const dialog = await screen.findByRole('dialog');
  return { user, dialog };
}

describe('ContainerUpdatesTab delete', () => {
  const deleted = vi.fn();

  beforeEach(() => {
    deleted.mockReset();
    grantPermissions(['updates.view', 'updates.manage']);
    server.use(
      http.get('*/api/updates', () =>
        HttpResponse.json({ success: true, data: { items: [policy], total: 1, page: 1, perPage: 25 } }),
      ),
      http.get('*/api/updates/webhooks', () => HttpResponse.json({ success: true, data: [] })),
      http.get('*/api/updates/runner', () =>
        HttpResponse.json({ success: true, data: { enabled: false, attached: true } }),
      ),
      http.delete('*/api/updates/p1', () => {
        deleted();
        return new HttpResponse(null, { status: 204 });
      }),
    );
  });

  it('deletes nothing without confirmation', async () => {
    const { user, dialog } = await openDelete();
    expect(within(dialog).getByText('Delete the policy nightly?')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(deleted).not.toHaveBeenCalled();
  });

  it('deletes once confirmed', async () => {
    const { user, dialog } = await openDelete();
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(deleted).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('is disabled and names the key when updates.manage is missing', async () => {
    grantPermissions(['updates.view']);
    const user = userEvent.setup();
    renderWithProviders(<ContainerUpdatesTab />);
    await screen.findByText('nightly');
    const button = screen.getByRole('button', { name: 'Delete' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the updates.manage permission')).not.toHaveLength(0);
    expect(deleted).not.toHaveBeenCalled();
  });

  it("shows the server's message and keeps the dialog open when the delete fails", async () => {
    const message = 'database is locked: the policy is being run right now';
    server.use(
      http.delete('*/api/updates/p1', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.update.remove_failed' }, { status: 500 }),
      ),
    );
    const { user, dialog } = await openDelete();
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(message);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('sends one request on a double click while the response is held', async () => {
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.delete('*/api/updates/p1', async () => {
        deleted();
        await gate;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { user, dialog } = await openDelete();
    const confirm = within(dialog).getByRole('button', { name: 'Delete' });
    await user.dblClick(confirm);
    await user.click(confirm);
    release();
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(deleted).toHaveBeenCalledTimes(1);
  });
});
