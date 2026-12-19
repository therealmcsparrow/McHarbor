// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { SecretLeaksTab } from './SecretLeaksTab';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const asked = vi.fn();

describe('SecretLeaksTab', () => {
  beforeEach(() => {
    asked.mockReset();
    server.use(
      http.get('*/api/leakscan/findings', ({ request }) => {
        const secretId = new URL(request.url).searchParams.get('secretId');
        asked(secretId);
        const items =
          secretId === 's1'
            ? [
                {
                  id: 'f1',
                  kind: 'compose',
                  class: 'leak',
                  status: 'open',
                  resourceName: 'shop',
                  secretVersion: 1,
                  lastSeen: '2026-12-19T09:00:00Z',
                },
              ]
            : [];
        return HttpResponse.json({
          success: true,
          data: { items, total: items.length, page: 1, perPage: 200, totalPages: 1 },
        });
      }),
    );
  });

  it('lists where this secret leaked, asking for this secret only', async () => {
    grantPermissions(['secrets.view', 'leakscan.view']);
    renderWithProviders(
      <MemoryRouter>
        <SecretLeaksTab secretId="s1" />
      </MemoryRouter>,
    );
    expect(await screen.findByText('shop')).toBeInTheDocument();
    expect(screen.getByText('Leak')).toBeInTheDocument();
    expect(screen.getByText(/Compose file/)).toBeInTheDocument();
    expect(asked).toHaveBeenCalledWith('s1');
  });

  it('without leakscan.view names the key and asks for nothing', async () => {
    grantPermissions(['secrets.view']);
    renderWithProviders(<SecretLeaksTab secretId="s1" />);
    expect(await screen.findByText(/leakscan\.view/)).toBeInTheDocument();
    expect(asked).not.toHaveBeenCalled();
    expect(screen.queryByText('shop')).not.toBeInTheDocument();
  });
});
