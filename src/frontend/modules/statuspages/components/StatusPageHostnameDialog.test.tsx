// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { StatusPage } from '../hooks/useStatusPages';
import { StatusPageHostnameDialog } from './StatusPageHostnameDialog';

const page: StatusPage = {
  id: 'page-1',
  slug: 'main',
  title: 'Main',
  description: '',
  published: true,
  showIncidents: true,
  showTargets: false,
  items: [],
  customHostname: '',
  hostnameStatus: '',
  hostnameDetail: '',
  hiddenItems: 0,
  createdBy: 'admin',
  createdAt: '2026-12-02T10:00:00Z',
  updatedAt: '2026-12-02T10:00:00Z',
};

function support(available: boolean) {
  server.use(
    http.get('*/api/status-pages/hostname-support', () => HttpResponse.json({ success: true, data: { available } })),
  );
}

describe('StatusPageHostnameDialog', () => {
  it('disables the field and says why when no plugin can publish a hostname', async () => {
    grantPermissions(['status_pages.manage']);
    support(false);
    renderWithProviders(<StatusPageHostnameDialog page={page} onClose={vi.fn()} />);
    expect(await screen.findByText(/No installed plugin can publish a hostname/)).toBeInTheDocument();
    expect(screen.getByLabelText('Hostname')).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('sends the typed hostname once a provider exists', async () => {
    grantPermissions(['status_pages.manage']);
    support(true);
    const bodies: unknown[] = [];
    server.use(
      http.put('*/api/status-pages/page-1/hostname', async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({
          success: true,
          data: { ...page, customHostname: 'status.example.com', hostnameStatus: 'pending' },
        });
      }),
    );
    const onClose = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<StatusPageHostnameDialog page={page} onClose={onClose} />);
    const input = await screen.findByLabelText('Hostname');
    await waitFor(() => expect(input).toBeEnabled());
    await user.type(input, 'status.example.com');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(bodies).toEqual([{ hostname: 'status.example.com' }]);
  });

  it('warns, without blocking the save, when the typed hostname does not resolve', async () => {
    grantPermissions(['status_pages.manage']);
    support(true);
    server.use(
      http.get('*/api/status-pages/hostname-check', ({ request }) =>
        HttpResponse.json({
          success: true,
          data: {
            hostname: new URL(request.url).searchParams.get('hostname'),
            status: 'unresolved',
            addresses: [],
            pointsHere: false,
          },
        }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<StatusPageHostnameDialog page={page} onClose={vi.fn()} />);
    const input = await screen.findByLabelText('Hostname');
    await waitFor(() => expect(input).toBeEnabled());
    await user.type(input, 'status.example.com');
    await user.click(screen.getByRole('button', { name: 'Check DNS' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('status.example.com does not resolve yet');
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });

  it('lists the addresses a hostname resolves to', async () => {
    grantPermissions(['status_pages.manage']);
    support(true);
    server.use(
      http.get('*/api/status-pages/hostname-check', () =>
        HttpResponse.json({
          success: true,
          data: { hostname: 'status.example.com', status: 'resolved', addresses: ['198.51.100.4'], pointsHere: false },
        }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<StatusPageHostnameDialog page={page} onClose={vi.fn()} />);
    const input = await screen.findByLabelText('Hostname');
    await waitFor(() => expect(input).toBeEnabled());
    await user.type(input, 'status.example.com');
    await user.click(screen.getByRole('button', { name: 'Check DNS' }));
    expect(await screen.findByRole('status')).toHaveTextContent('resolves to 198.51.100.4');
  });
});
