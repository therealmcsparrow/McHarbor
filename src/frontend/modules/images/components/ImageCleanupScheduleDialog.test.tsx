// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ImageCleanupScheduleDialog } from './ImageCleanupScheduleDialog';
import { useEnvironmentStore } from '@resources/stores/environment';
import type { CleanupSchedule } from '@resources/hooks/useImageCleanup';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const saved: CleanupSchedule = {
  id: 's1',
  environmentId: 'env-1',
  enabled: true,
  cron: '0 3 * * 0',
  olderThanDays: 30,
  keepLabels: ['keep'],
  danglingOnly: false,
  lastRunAt: '2026-12-13T03:00:00Z',
  lastResult: { removed: 2, bytesFreed: 2_097_152, errors: ['old/app:1: conflict: image is referenced'] },
  nextRunAt: '2026-12-20T03:00:00Z',
  updatedAt: '2026-12-10T10:00:00Z',
};

function serveSchedule(schedule: CleanupSchedule | null) {
  server.use(http.get('*/api/images/cleanup-schedule', () => HttpResponse.json({ success: true, data: schedule })));
}

describe('ImageCleanupScheduleDialog', () => {
  beforeEach(() => {
    useEnvironmentStore.setState({ currentId: 'env-1' });
    grantPermissions(['images.view', 'images.manage']);
  });

  it('shows the saved schedule in readable form with its next run and last result', async () => {
    serveSchedule(saved);
    renderWithProviders(<ImageCleanupScheduleDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');

    const runs = (await within(dialog).findByText('Runs')).nextElementSibling;
    expect(runs).toHaveTextContent('Every Sunday at 03:00');
    const next = within(dialog).getByText('Next run').nextElementSibling;
    expect(next?.textContent?.trim()).not.toBe('-');
    expect(next).toHaveTextContent('2026');
    expect(within(dialog).getByText(/removed 2 images, freed 2 MB/)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: /View/i })).toBeInTheDocument();
    expect(within(dialog).getByDisplayValue('30')).toBeInTheDocument();
    expect(within(dialog).getByDisplayValue('keep')).toBeInTheDocument();
  });

  it('says so when the environment has no schedule', async () => {
    serveSchedule(null);
    renderWithProviders(<ImageCleanupScheduleDialog open onOpenChange={vi.fn()} />);
    expect(await screen.findByText('No cleanup schedule is set on this environment.')).toBeInTheDocument();
  });

  it('saves the edited schedule with one PUT and closes', async () => {
    serveSchedule(null);
    const bodies = vi.fn();
    server.use(
      http.put('*/api/images/cleanup-schedule', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: saved });
      }),
    );
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    renderWithProviders(<ImageCleanupScheduleDialog open onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByText('No cleanup schedule is set on this environment.');

    await user.type(within(dialog).getByLabelText('Keep images with these labels'), 'keep');
    await user.click(within(dialog).getByRole('button', { name: 'Save schedule' }));

    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(bodies).toHaveBeenCalledTimes(1);
    expect(bodies.mock.calls[0]?.[0]).toEqual({
      enabled: true,
      cron: '0 3 * * 0',
      olderThanDays: 14,
      keepLabels: ['keep'],
      danglingOnly: false,
    });
  });

  it('keeps the dialog open and shows the server message when the schedule is refused', async () => {
    serveSchedule(null);
    server.use(
      http.put('*/api/images/cleanup-schedule', () =>
        HttpResponse.json(
          {
            success: false,
            error: 'The cleanup schedule is not a valid cron expression',
            code: 'err.image.cleanup_cron_invalid',
          },
          { status: 400 },
        ),
      ),
    );
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    renderWithProviders(<ImageCleanupScheduleDialog open onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByText('No cleanup schedule is set on this environment.');

    await user.click(within(dialog).getByRole('button', { name: 'Save schedule' }));

    expect(await within(dialog).findByText('The cleanup schedule is not a valid cron expression')).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });

  it('disables Save, naming images.manage, without the permission', async () => {
    grantPermissions(['images.view']);
    serveSchedule(saved);
    const user = userEvent.setup();
    renderWithProviders(<ImageCleanupScheduleDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    const save = await within(dialog).findByRole('button', { name: 'Save schedule' });

    expect(save).toBeDisabled();
    await user.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the images.manage permission')).not.toHaveLength(0);
  });
});
