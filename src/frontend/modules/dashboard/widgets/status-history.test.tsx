// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import StatusHistoryWidget from '@widgets/status-history/StatusHistoryWidget';
import enBundle from '@widgets/status-history/i18n/en.json';
import { useEnvironmentStore } from '@resources/stores/environment';
import { i18n } from '../../../test/i18n';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { grantPermissions, resetPermissions } from '../../../test/permissions';
import { BUILTIN_WIDGET_DEFINITIONS } from './catalog';

function subject(over: Record<string, unknown>) {
  return {
    subjectType: 'container',
    subjectId: 'web',
    subjectName: 'web',
    groupKey: 'shop',
    status: 'up',
    detail: 'running',
    since: '2026-12-01T00:00:00Z',
    uptime24h: 100,
    uptime7d: 100,
    uptime30d: 100,
    firstSeen: '2026-12-01T00:00:00Z',
    environmentId: 'env-1',
    ...over,
  };
}

function renderWidget() {
  i18n.addResourceBundle('en', 'dashboard', enBundle, true, true);
  return renderWithProviders(<StatusHistoryWidget colSpan={4} typeId="status-history" />);
}

describe('status-history widget', () => {
  beforeEach(() => useEnvironmentStore.setState({ currentId: 'env-1' }));
  afterEach(() => resetPermissions());

  it('is registered in the built-in catalog', () => {
    expect(BUILTIN_WIDGET_DEFINITIONS.some((d) => d.id === 'status-history')).toBe(true);
  });

  it('lists the least available subject first and counts what is down', async () => {
    grantPermissions(['availability.view']);
    server.use(
      http.get('*/api/availability/subjects', ({ request }) => {
        expect(new URL(request.url).searchParams.get('env')).toBe('env-1');
        return HttpResponse.json({
          success: true,
          data: {
            items: [
              subject({ subjectId: 'web', subjectName: 'web', uptime7d: 99.9 }),
              subject({
                subjectType: 'k8s_pod',
                subjectId: 'uid-1',
                subjectName: 'api-0',
                status: 'down',
                uptime7d: 80.04,
              }),
              subject({ subjectType: 'environment', subjectId: 'env-1', subjectName: 'prod' }),
            ],
            total: 3,
          },
        });
      }),
      http.get('*/api/availability/timeline', () =>
        HttpResponse.json({
          success: true,
          data: { subjectType: 'environment', subjectId: 'env-1', from: '', to: '', buckets: [] },
        }),
      ),
    );
    renderWidget();
    expect(await screen.findByText('1 down')).toBeInTheDocument();
    // jsdom measures no height, so the tile fits one row: it must be the worst one.
    const rows = screen.getAllByText(/% 7 d$/);
    expect(rows[0]).toHaveTextContent('80% 7 d');
    expect(screen.getByText('api-0')).toBeInTheDocument();
    expect(screen.getByText('1 more')).toBeInTheDocument();
    // The environment is drawn as the strip, not listed as a row.
    expect(screen.queryByText('prod')).not.toBeInTheDocument();
  });

  it('names the missing key instead of loading for a viewer without availability.view', async () => {
    grantPermissions(['containers.view']);
    const fetched = vi.fn();
    server.use(
      http.get('*/api/availability/*', () => {
        fetched();
        return HttpResponse.json({ success: true, data: { items: [], total: 0 } });
      }),
    );
    renderWidget();
    expect(await screen.findByText('Requires the availability.view permission')).toBeInTheDocument();
    expect(fetched).not.toHaveBeenCalled();
  });
});
