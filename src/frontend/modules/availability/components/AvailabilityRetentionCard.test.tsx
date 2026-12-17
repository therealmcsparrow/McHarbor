// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { fireEvent, screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { grantPermissions, resetPermissions } from '../../../test/permissions';
import { moduleRegistry } from '@core/module/registry';
import '@core/router/modules';
import { AvailabilityRetentionCard } from './AvailabilityRetentionCard';

function serve(retentionDays = 90) {
  const saved = vi.fn();
  server.use(
    http.get('*/api/availability/settings', () => HttpResponse.json({ success: true, data: { retentionDays } })),
    http.put('*/api/availability/settings', async ({ request }) => {
      saved(await request.json());
      return HttpResponse.json({ success: true, message: 'Availability settings saved' });
    }),
  );
  return saved;
}

describe('availability retention card', () => {
  afterEach(() => resetPermissions());

  it('loads the stored retention and saves the edited one', async () => {
    grantPermissions(['settings.view', 'settings.manage']);
    const saved = serve(120);
    renderWithProviders(<AvailabilityRetentionCard />);
    const input = await screen.findByDisplayValue('120');
    fireEvent.change(input, { target: { value: '30' } });
    fireEvent.blur(input);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(saved).toHaveBeenCalledWith({ retentionDays: 30 }));
  });

  it('keeps Save disabled for a viewer who may only read, so nothing is sent', async () => {
    grantPermissions(['settings.view']);
    const saved = serve();
    renderWithProviders(<AvailabilityRetentionCard />);
    await screen.findByDisplayValue('90');
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    fireEvent.click(save);
    expect(saved).not.toHaveBeenCalled();
  });
});

describe('availability module', () => {
  it('fills the container, environment and retention slots the host renders', () => {
    for (const slot of ['container.overview', 'environment.overview', 'settings.retention'] as const) {
      expect(moduleRegistry.slot(slot).map((c) => c.id)).toContain('availability');
    }
  });
});
