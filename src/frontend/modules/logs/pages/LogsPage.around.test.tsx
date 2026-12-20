// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it } from 'vitest';
import { useEnvironmentStore } from '@resources/stores/environment';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { grantPermissions } from '../../../test/permissions';
import LogsPage from './LogsPage';

class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

const seen: Array<Record<string, string>> = [];

beforeEach(() => {
  seen.length = 0;
  grantPermissions(['logs.view']);
  useEnvironmentStore.setState({ currentId: 'env-1' });
  server.use(
    http.get('*/api/containers', () =>
      HttpResponse.json({
        success: true,
        data: [
          { Id: 'abc123', Names: ['/web'] },
          { Id: 'def456', Names: ['/db'] },
        ],
      }),
    ),
    http.get('*/api/containers/def456/logs', ({ request }) => {
      seen.push({ container: 'def456', ...Object.fromEntries(new URL(request.url).searchParams) });
      return HttpResponse.json({ success: true, data: { logs: '2026-12-19T10:00:05.400000000Z other' } });
    }),
    http.get('*/api/table-views/*', () => HttpResponse.json({ success: true, data: { filters: [] } })),
    http.get('*/api/containers/abc123/logs', ({ request }) => {
      seen.push(Object.fromEntries(new URL(request.url).searchParams));
      return HttpResponse.json({
        success: true,
        data: {
          logs: [
            '2026-12-19T09:59:00.000000000Z before',
            '2026-12-19T10:00:05.400000000Z the leaked line',
            '2026-12-19T10:01:00.000000000Z after',
          ].join('\n'),
        },
      });
    }),
  );
});

describe('LogsPage opened from a finding link', () => {
  it('reads the window around the timestamp and marks the nearest line', async () => {
    renderWithProviders(
      <MemoryRouter initialEntries={['/logs?container=abc123&at=2026-12-19T10:00:05.5Z']}>
        <LogsPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(seen).toHaveLength(1));
    expect(seen[0]?.since).toBe('2026-12-19T09:58:05.500Z');
    expect(seen[0]?.until).toBe('2026-12-19T10:02:05.500Z');
    expect(seen[0]?.tail).toBeUndefined();
    const marked = await screen.findByText(/the leaked line/);
    expect(marked).toHaveAttribute('aria-current', 'true');
    expect(screen.getByText(/before/)).not.toHaveAttribute('aria-current');
  });

  it('keeps the last lines when the link carries no timestamp', async () => {
    renderWithProviders(
      <MemoryRouter initialEntries={['/logs?container=abc123']}>
        <LogsPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(seen).toHaveLength(1));
    expect(seen[0]?.since).toBeUndefined();
    expect(seen[0]?.tail).toBe('500');
  });

  it('drops the window when another container is picked', async () => {
    renderWithProviders(
      <MemoryRouter initialEntries={['/logs?container=abc123&at=2026-12-19T10:00:05.5Z']}>
        <LogsPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(seen).toHaveLength(1));
    await userEvent.click(await screen.findByRole('button', { name: /web/ }));
    await userEvent.click(await screen.findByText('db'));
    await waitFor(() => expect(seen.some((q) => q.container === 'def456')).toBe(true));
    const other = seen.find((q) => q.container === 'def456');
    expect(other?.since).toBeUndefined();
    expect(other?.tail).toBe('500');
  });
});
