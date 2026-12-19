// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ScanDigestDialog } from './ScanDigestDialog';
import type { ScanDigest } from '../hooks/useScanDigests';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

const existing: ScanDigest = {
  id: 'd1',
  name: 'Weekly',
  enabled: true,
  environments: ['env-1'],
  channels: ['ch-1'],
  severityFloor: 'high',
  includeNew: true,
  fixableOnly: false,
  includeTotals: true,
  includeTopImages: true,
  topN: 10,
  sendWhenEmpty: false,
  cron: '0 8 * * 1',
  lastRunAt: '',
  lastResult: null,
  nextRunAt: '2026-12-21T07:00:00Z',
  createdAt: '2026-12-01T10:00:00Z',
  updatedAt: '2026-12-01T10:00:00Z',
};

describe('ScanDigestDialog', () => {
  const saves = vi.fn();
  const channelSettingsCalls = vi.fn();

  beforeEach(() => {
    saves.mockReset();
    channelSettingsCalls.mockReset();
    grantPermissions(['scans.view', 'scans.digests.manage']);
    server.use(
      http.get('*/api/environments', () =>
        HttpResponse.json({ success: true, data: [{ id: 'env-1', name: 'Production' }] }),
      ),
      // The picker reads the digest's own route, which the manage key opens; the settings route is never called.
      http.get('*/api/scans/digests/channels', () =>
        HttpResponse.json({ success: true, data: [{ id: 'ch-1', name: 'Ops chat', type: 'ntfy' }] }),
      ),
      http.get('*/api/communication-channels', () => {
        channelSettingsCalls();
        return HttpResponse.json(
          { success: false, error: 'forbidden', code: 'err.rbac.permission_denied' },
          { status: 403 },
        );
      }),
      http.post('*/api/scans/digests', async ({ request }) => {
        saves('POST', await request.json());
        return HttpResponse.json({ success: true, data: existing }, { status: 201 });
      }),
      http.put('*/api/scans/digests/d1', async ({ request }) => {
        saves('PUT', await request.json());
        return HttpResponse.json({ success: true, data: existing });
      }),
    );
  });

  it('creates a digest from a name and a chosen channel, leaving the schedule readable and weekly by default', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    renderWithProviders(<ScanDigestDialog open digest={null} onClose={onClose} />);
    const dialog = await screen.findByRole('dialog');

    const save = within(dialog).getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    expect(within(dialog).getByText('Give the digest a name.')).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText('Name'), 'Security weekly');
    expect(within(dialog).getByText('Choose at least one channel.')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Channels' }));
    await user.click(await screen.findByRole('option', { name: /Ops chat/ }));
    // A disabled channel is never offered.
    expect(channelSettingsCalls).not.toHaveBeenCalled();
    await user.keyboard('{Escape}');

    await waitFor(() => expect(within(dialog).getByRole('button', { name: 'Save' })).toBeEnabled());
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());

    expect(saves).toHaveBeenCalledTimes(1);
    expect(saves).toHaveBeenCalledWith(
      'POST',
      expect.objectContaining({
        name: 'Security weekly',
        channels: ['ch-1'],
        environments: [],
        severityFloor: 'high',
        includeNew: true,
        includeTotals: true,
        includeTopImages: true,
        sendWhenEmpty: false,
        enabled: true,
        topN: 10,
      }),
    );
  });

  it('opens an existing weekly digest without rewriting its schedule, and saves it to its own id', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ScanDigestDialog open digest={existing} onClose={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    const name = within(dialog).getByLabelText('Name');
    expect(name).toHaveValue('Weekly');
    await user.type(name, ' digest');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(saves).toHaveBeenCalledTimes(1));
    expect(saves).toHaveBeenCalledWith(
      'PUT',
      expect.objectContaining({
        name: 'Weekly digest',
        cron: '0 8 * * 1',
        channels: ['ch-1'],
        environments: ['env-1'],
      }),
    );
  });

  it('refuses a digest with every section switched off', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ScanDigestDialog open digest={existing} onClose={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    for (const label of ['New since the last digest', 'Totals per severity', 'Top images']) {
      await user.click(within(dialog).getByRole('switch', { name: label }));
    }
    expect(within(dialog).getByText('Switch on at least one section of the digest.')).toBeInTheDocument();
    const save = within(dialog).getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    await user.click(save);
    expect(saves).not.toHaveBeenCalled();
  });

  it('disables Save naming scans.digests.manage when the key is missing', async () => {
    grantPermissions(['scans.view']);
    const user = userEvent.setup();
    renderWithProviders(<ScanDigestDialog open digest={existing} onClose={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    const save = within(dialog).getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    await user.click(save);
    expect(saves).not.toHaveBeenCalled();
    await user.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the scans.digests.manage permission')).not.toHaveLength(0);
  });
});
