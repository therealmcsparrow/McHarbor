// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18n from 'i18next';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { useEnvironmentStore } from '@resources/stores/environment';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { clearPluginCapabilities, givePluginCapabilities } from '../../../test/plugin-capabilities';
import { grantPermissions } from '../../../test/permissions';
import LogsPage from './LogsPage';

const store = {
  plugin: 'logging-demo',
  kind: 'log-store',
  labelKey: 'store.label',
  labelNs: 'logdemo',
  filters: [{ key: 'container' as const, labelKey: 'filters.container' }],
  routePermissions: { query: 'demo.query', labels: 'demo.query' },
};

let containersAnswered = 0;
const storedEnvs: string[] = [];

beforeAll(() => {
  i18n.addResourceBundle('en', 'logdemo', { filters: { container: 'Container' } }, true, true);
});

beforeEach(() => {
  grantPermissions(['logs.view', 'demo.query']);
  containersAnswered = 0;
  storedEnvs.length = 0;
  useEnvironmentStore.setState({ currentId: 'env-1' });
  server.use(
    http.get('*/api/containers', () => {
      containersAnswered += 1;
      return HttpResponse.json({ success: true, data: [] });
    }),
    http.get('*/api/table-views/*', () => HttpResponse.json({ success: true, data: { filters: [] } })),
    http.get('*/api/logs/stored', ({ request }) => {
      const url = new URL(request.url);
      storedEnvs.push(url.searchParams.get('env') ?? '');
      // Mirrors the backend: a store only answers for the environment it was asked about.
      if (url.searchParams.get('env') !== 'env-1') return HttpResponse.json({ success: true, data: { lines: [] } });
      return HttpResponse.json({
        success: true,
        data: { lines: [{ ts: '2026-12-01T10:00:00Z', line: 'stored boom', labels: { container: 'web' } }] },
      });
    }),
    http.get('*/api/logs/stored/labels', () =>
      HttpResponse.json({ success: true, data: { labels: { container: ['web'] } } }),
    ),
  );
});

afterEach(() => clearPluginCapabilities());

function renderPage() {
  return renderWithProviders(
    <MemoryRouter>
      <LogsPage />
    </MemoryRouter>,
  );
}

describe('LogsPage stored mode', () => {
  it('shows no Live | Stored toggle when no plugin declares a log store', async () => {
    clearPluginCapabilities();
    renderPage();
    await waitFor(() => expect(containersAnswered).toBeGreaterThan(0));
    expect(await screen.findByText('Select a container to view logs')).toBeInTheDocument();
    expect(screen.queryByRole('group', { name: 'Log source' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Stored' })).toBeNull();
  });

  it('offers the toggle with a log store and searches stored lines for the current environment', async () => {
    givePluginCapabilities([store]);
    renderPage();
    const stored = await screen.findByRole('button', { name: 'Stored' });
    await userEvent.click(stored);
    expect(await screen.findByText(/stored boom/)).toBeInTheDocument();
    expect(storedEnvs.every((env) => env === 'env-1')).toBe(true);
    expect(screen.queryByText(/Shared store/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Container' })).toBeInTheDocument();
  });

  it('marks entries from a shared single-tenant store', async () => {
    server.use(
      http.get('*/api/logs/stored', () =>
        HttpResponse.json({
          success: true,
          data: { shared: true, lines: [{ ts: '2026-12-01T10:00:00Z', line: 'shared boom' }] },
        }),
      ),
    );
    givePluginCapabilities([store]);
    renderPage();
    await userEvent.click(await screen.findByRole('button', { name: 'Stored' }));
    expect(await screen.findByText(/shared boom/)).toBeInTheDocument();
    expect(screen.getByText('Shared store: entries may come from any connected environment')).toBeInTheDocument();
  });

  it('hides the toggle from someone without the store’s own query key', async () => {
    grantPermissions(['logs.view']);
    givePluginCapabilities([store]);
    renderPage();
    await waitFor(() => expect(containersAnswered).toBeGreaterThan(0));
    expect(await screen.findByText('Select a container to view logs')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Stored' })).toBeNull();
    expect(storedEnvs).toHaveLength(0);
  });

  it('drops the toggle again once the declaring plugin is no longer loaded', async () => {
    givePluginCapabilities([store], ['logging-demo']);
    renderPage();
    await waitFor(() => expect(containersAnswered).toBeGreaterThan(0));
    expect(screen.queryByRole('button', { name: 'Stored' })).toBeNull();
  });
});
