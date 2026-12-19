// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { LeakRunsCard } from './LeakRunsCard';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

describe('LeakRunsCard', () => {
  beforeEach(() => grantPermissions(['leakscan.view']));

  it('shows a queued run as Queued, never as a raw key', async () => {
    server.use(
      http.get('*/api/leakscan/runs', () =>
        HttpResponse.json({
          success: true,
          data: [
            {
              id: 'r1',
              trigger: 'manual',
              startedAt: '2026-12-19T10:00:00Z',
              status: 'queued',
              bytesScanned: 0,
              findingsNew: 0,
              partial: false,
              remainder: [],
              failed: [],
            },
          ],
        }),
      ),
    );
    renderWithProviders(<LeakRunsCard />);
    expect(await screen.findByText('Queued')).toBeInTheDocument();
    expect(screen.queryByText('runs.status.queued')).not.toBeInTheDocument();
  });
});
