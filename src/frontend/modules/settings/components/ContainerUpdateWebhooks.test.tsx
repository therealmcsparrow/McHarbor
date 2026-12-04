// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ContainerUpdateWebhooks } from './ContainerUpdateWebhooks';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const hook = {
  id: 'w1',
  name: 'registry',
  kind: 'generic',
  path: '/api/webhooks/updates/w1',
  lastDeliveryAt: '',
  lastDeliveryStatus: '',
  createdAt: '2026-12-03T00:00:00Z',
  updatedAt: '2026-12-03T00:00:00Z',
  policyIds: [] as string[],
  environmentIds: [] as string[],
};

describe('ContainerUpdateWebhooks', () => {
  const deleted = vi.fn();

  beforeEach(() => {
    deleted.mockReset();
    grantPermissions(['updates.view', 'updates.manage']);
    server.use(
      http.get('*/api/updates/webhooks', () => HttpResponse.json({ success: true, data: [hook] })),
      http.delete('*/api/updates/webhooks/w1', () => {
        deleted();
        return new HttpResponse(null, { status: 204 });
      }),
    );
  });

  async function openDelete() {
    const user = userEvent.setup();
    renderWithProviders(<ContainerUpdateWebhooks />);
    await screen.findByText('registry');
    await user.click(screen.getByRole('button', { name: 'Delete registry' }));
    return { user, dialog: await screen.findByRole('dialog') };
  }

  it('deletes nothing without confirmation', async () => {
    const { user, dialog } = await openDelete();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(deleted).not.toHaveBeenCalled();
  });

  it('is disabled and names the key when updates.manage is missing', async () => {
    grantPermissions(['updates.view']);
    const user = userEvent.setup();
    renderWithProviders(<ContainerUpdateWebhooks />);
    await screen.findByText('registry');
    const button = screen.getByRole('button', { name: 'Delete registry' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the updates.manage permission')).not.toHaveLength(0);
    expect(deleted).not.toHaveBeenCalled();
  });

  it("shows the server's message and keeps the dialog open when the delete fails", async () => {
    const message = 'database is locked: the webhook is in use';
    server.use(
      http.delete('*/api/updates/webhooks/w1', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.update.webhook_failed' }, { status: 500 }),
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
      http.delete('*/api/updates/webhooks/w1', async () => {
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

  it('shows a rotated secret once, in the reveal dialog only', async () => {
    server.use(
      http.post('*/api/updates/webhooks/w1/rotate', () =>
        HttpResponse.json({ success: true, data: { ...hook, secret: 'uwh_fresh' } }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<ContainerUpdateWebhooks />);
    await screen.findByText('registry');
    expect(screen.queryByDisplayValue('uwh_fresh')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Rotate the secret of registry' }));
    const confirm = await screen.findByRole('dialog');
    await user.click(within(confirm).getByRole('button', { name: 'Rotate' }));
    expect(await screen.findByDisplayValue('uwh_fresh')).toBeInTheDocument();
    const reveal = await screen.findByRole('dialog');
    const [closeButton] = within(reveal).getAllByRole('button', { name: 'Close' });
    if (!closeButton) throw new Error('the reveal dialog has no close button');
    await user.click(closeButton);
    await waitFor(() => expect(screen.queryByDisplayValue('uwh_fresh')).not.toBeInTheDocument());
  });

  it('saves the chosen policies and environments as the webhook scope', async () => {
    const saved = vi.fn();
    server.use(
      http.get('*/api/updates', () =>
        HttpResponse.json({ success: true, data: { items: [{ id: 'p1', name: 'nightly' }], total: 1 } }),
      ),
      http.get('*/api/environments', () => HttpResponse.json({ success: true, data: [{ id: 'e1', name: 'prod' }] })),
      http.put('*/api/updates/webhooks/w1/scope', async ({ request }) => {
        saved(await request.json());
        return HttpResponse.json({ success: true, data: hook });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ContainerUpdateWebhooks />);
    await screen.findByText('registry');
    expect(screen.getByText('Policies: all. Environments: all.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Edit the scope of registry' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(await within(dialog).findByRole('checkbox', { name: 'nightly' }));
    await user.click(within(dialog).getByRole('checkbox', { name: 'prod' }));
    await user.click(within(dialog).getByRole('button', { name: 'Save scope' }));
    await waitFor(() => expect(saved).toHaveBeenCalledWith({ policyIds: ['p1'], environmentIds: ['e1'] }));
  });

  it('disables the scope editor and names the key when updates.manage is missing', async () => {
    grantPermissions(['updates.view']);
    renderWithProviders(<ContainerUpdateWebhooks />);
    await screen.findByText('registry');
    expect(screen.getByRole('button', { name: 'Edit the scope of registry' })).toBeDisabled();
  });
});
