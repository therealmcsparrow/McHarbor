// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PruneImagesDialog } from './PruneImagesDialog';
import { appToast } from '@resources/utils/toast';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const outcome = {
  dryRun: true,
  SpaceReclaimed: 1_048_576,
  candidates: [{ id: 'sha256:aaa', name: 'old/app:1', size: 1_048_576, ageDays: 40, reason: 'older_than' }],
};

describe('PruneImagesDialog options and preview', () => {
  const bodies = vi.fn();

  beforeEach(() => {
    bodies.mockReset();
    grantPermissions(['images.manage']);
    server.use(
      http.post('*/api/images/prune', async ({ request }) => {
        const body = (await request.json()) as { dryRun?: boolean };
        bodies(body);
        return HttpResponse.json({ success: true, data: body.dryRun ? outcome : { ...outcome, dryRun: false } });
      }),
    );
  });

  it('lists image, size, age and reason on Preview and removes nothing', async () => {
    const user = userEvent.setup();
    renderWithProviders(<PruneImagesDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');

    await user.click(within(dialog).getByRole('button', { name: 'Preview' }));

    expect(await within(dialog).findByText('old/app:1')).toBeInTheDocument();
    expect(within(dialog).getByText('1 MB')).toBeInTheDocument();
    expect(within(dialog).getByText('40 days')).toBeInTheDocument();
    expect(within(dialog).getByText('Unused and past the age limit')).toBeInTheDocument();
    expect(bodies).toHaveBeenCalledTimes(1);
    expect(bodies).toHaveBeenCalledWith(expect.objectContaining({ dryRun: true, olderThanDays: 0 }));
  });

  it('sends the chosen filters, and never dryRun, when confirmed', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    renderWithProviders(<PruneImagesDialog open onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');

    await user.type(within(dialog).getByLabelText('Keep images with these labels'), 'keep, tier=gold');
    await user.click(within(dialog).getByRole('switch', { name: 'Dangling images only' }));
    await user.click(within(dialog).getByRole('button', { name: 'Prune Unused' }));

    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(bodies).toHaveBeenCalledTimes(1);
    expect(bodies.mock.calls[0]?.[0]).toEqual({
      olderThanDays: 0,
      keepLabels: ['keep', 'tier=gold'],
      danglingOnly: true,
    });
  });

  it('drops a preview when the filters change, so it never describes other settings', async () => {
    const user = userEvent.setup();
    renderWithProviders(<PruneImagesDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');

    await user.click(within(dialog).getByRole('button', { name: 'Preview' }));
    await within(dialog).findByText('old/app:1');
    await user.click(within(dialog).getByRole('switch', { name: 'Dangling images only' }));

    expect(within(dialog).queryByText('old/app:1')).not.toBeInTheDocument();
  });

  it('shows the server message when the preview is refused', async () => {
    server.use(
      http.post('*/api/images/prune', () =>
        HttpResponse.json(
          { success: false, error: 'The prune options are not valid', code: 'err.image.prune_options_invalid' },
          { status: 400 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<PruneImagesDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');

    await user.click(within(dialog).getByRole('button', { name: 'Preview' }));

    expect(await within(dialog).findByText('The prune options are not valid')).toBeInTheDocument();
  });

  it('names the images Docker refused to remove, with its own message, after a prune', async () => {
    server.use(
      http.post('*/api/images/prune', () =>
        HttpResponse.json({
          success: true,
          data: {
            dryRun: false,
            SpaceReclaimed: 0,
            candidates: [],
            errors: ['old/app:1: conflict: image has dependent child images'],
          },
        }),
      ),
    );
    const warning = vi.spyOn(appToast, 'warning').mockImplementation(() => 'id');
    const user = userEvent.setup();
    renderWithProviders(<PruneImagesDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');

    await user.click(within(dialog).getByRole('button', { name: 'Prune Unused' }));

    await waitFor(() => expect(warning).toHaveBeenCalledTimes(1));
    expect(warning).toHaveBeenCalledWith(
      '1 image could not be removed',
      expect.objectContaining({ description: 'old/app:1: conflict: image has dependent child images' }),
    );
    warning.mockRestore();
  });

  it('shows no warning when every image went', async () => {
    const warning = vi.spyOn(appToast, 'warning').mockImplementation(() => 'id');
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    renderWithProviders(<PruneImagesDialog open onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');

    await user.click(within(dialog).getByRole('button', { name: 'Prune Unused' }));

    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(warning).not.toHaveBeenCalled();
    warning.mockRestore();
  });

  it('disables Preview, naming the permission, without images.manage', async () => {
    grantPermissions([]);
    renderWithProviders(<PruneImagesDialog open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('button', { name: 'Preview' })).toBeDisabled();
  });
});
