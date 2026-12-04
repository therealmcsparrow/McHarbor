// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { useEnvironmentStore } from '@resources/stores/environment';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { MaintenanceBanner } from './MaintenanceBanner';

const held = {
  environmentId: 'env-1',
  environmentName: 'prod',
  reason: 'kernel update',
  drain: false,
  source: 'manual',
  startedBy: 'op',
  startedAt: '2026-12-02T10:00:00Z',
};

describe('MaintenanceBanner', () => {
  beforeEach(() => {
    server.use(http.get('*/api/maintenance', () => HttpResponse.json({ success: true, data: [held] })));
  });

  it('names the selected environment and why it is quiet', async () => {
    useEnvironmentStore.setState({ currentId: 'env-1' });
    renderWithProviders(<MaintenanceBanner />);
    expect(await screen.findByText('prod is in maintenance')).toBeInTheDocument();
    expect(screen.getByText(/kernel update/)).toBeInTheDocument();
  });

  it('stays out of the way on an environment that is not in maintenance', async () => {
    useEnvironmentStore.setState({ currentId: 'env-2' });
    renderWithProviders(<MaintenanceBanner />);
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(screen.queryByText(/is in maintenance/)).not.toBeInTheDocument();
  });
});
