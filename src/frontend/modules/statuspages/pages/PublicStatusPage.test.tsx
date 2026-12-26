// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter, Route, Routes } from 'react-router';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import PublicStatusPage from './PublicStatusPage';

function mount(slug: string) {
  return renderWithProviders(
    <MemoryRouter initialEntries={[`/status/${slug}`]}>
      <Routes>
        <Route path="/status/:slug" element={<PublicStatusPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

const day = (date: string) => ({
  date,
  state: 'operational',
  uptimePercent: 100,
  downMinutes: 0,
  degradedMinutes: 0,
});

describe('PublicStatusPage', () => {
  it('renders the operator-typed names without a session or the app shell', async () => {
    const requested: string[] = [];
    server.use(
      http.get('*/api/public/status/main', ({ request }) => {
        requested.push(new URL(request.url).pathname);
        return HttpResponse.json({
          success: true,
          data: {
            title: 'Acme status',
            description: '',
            state: 'degraded',
            components: [
              { name: 'Website', state: 'operational', uptimePercent: 99.9, days: [day('2026-12-01')] },
              { name: 'Database', state: 'degraded', uptimePercent: null, days: [] },
            ],
            incidents: [{ component: 'Database', resolved: false, startedAt: '2026-12-01T10:00:00Z' }],
            generatedAt: '2026-12-02T10:00:00Z',
          },
        });
      }),
      http.all('*/api/*', ({ request }) => {
        requested.push(new URL(request.url).pathname);
        return HttpResponse.json({ success: false }, { status: 500 });
      }),
    );
    mount('main');
    expect(await screen.findByText('Acme status')).toBeInTheDocument();
    expect(screen.getByText('Website')).toBeInTheDocument();
    expect(screen.getByText('Some systems are degraded')).toBeInTheDocument();
    expect(screen.getByText('Disruption affecting Database')).toBeInTheDocument();
    expect(screen.queryByRole('navigation')).toBeNull();
    expect(requested.filter((p) => p !== '/api/public/status/main')).toEqual([]);
  });

  it('shows allowances where targets are published and opens a service into its days', async () => {
    const bad = { date: '2026-12-02', state: 'degraded', uptimePercent: 95, downMinutes: 62, degradedMinutes: 0 };
    const sla = (over: object) => ({
      uptime: { targetPercent: 99.9, percent: 100, allowedMinutes: 43, usedMinutes: 0, met: true, ...over },
      availability: null,
    });
    const component = (name: string, extra: object) => ({
      name,
      state: 'operational',
      uptimePercent: 99.9,
      days: [day('2026-12-01'), bad],
      sla: null,
      ...extra,
    });
    server.use(
      http.get('*/api/public/status/sla', () =>
        HttpResponse.json({
          success: true,
          data: {
            title: 'Acme status',
            description: '',
            state: 'operational',
            components: [
              component('Website', { sla: sla({ percent: 99.8, usedMinutes: 62, met: false }) }),
              component('Mail', { sla: sla({}) }),
              component('Wiki', {}),
            ],
            incidents: [],
            generatedAt: '2026-12-02T10:00:00Z',
          },
        }),
      ),
    );
    mount('sla');
    expect(await screen.findByText('Website is over its limit')).toBeInTheDocument();
    expect(screen.getByText('19 min over the limit')).toBeInTheDocument();
    expect(screen.getByText('Nothing used of 43 min')).toBeInTheDocument();
    // One figure on the page needs no switch, and a service without a target keeps its strip.
    expect(screen.queryByRole('group', { name: 'Figure to show' })).toBeNull();
    expect(screen.getByText('99.9% uptime')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /Website/ }));
    expect(screen.getAllByText('Down for 1 h 2 min').length).toBeGreaterThan(0);
  });

  it('shows one not-found message for a page that is unknown or unpublished', async () => {
    server.use(
      http.get('*/api/public/status/gone', () =>
        HttpResponse.json({ success: false, error: 'not found', code: 'err.status_page.not_found' }, { status: 404 }),
      ),
    );
    mount('gone');
    expect(await screen.findByText('Status page not found')).toBeInTheDocument();
  });
});
