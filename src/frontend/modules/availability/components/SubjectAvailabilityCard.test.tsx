// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { grantPermissions, resetPermissions } from '../../../test/permissions';
import { SubjectAvailabilityCard } from './SubjectAvailabilityCard';
import { BUCKETS_FOR_WINDOW } from '../hooks/useAvailability';

type Seen = { path: string; params: URLSearchParams };

type UptimeOverride = Partial<{
  upSeconds: number;
  degradedSeconds: number;
  downSeconds: number;
  observedSeconds: number;
  untrackedSeconds: number;
  trackedSince: string;
}>;

type TimelineBucketFixture = { from: string; to: string; status: string; detail?: string };

function serve(
  opts: {
    failUptime?: boolean;
    firstSeen?: string;
    uptime?: UptimeOverride;
    buckets?: TimelineBucketFixture[];
  } = {},
) {
  const seen: Seen[] = [];
  server.use(
    http.get('*/api/availability/uptime', ({ request }) => {
      const url = new URL(request.url);
      seen.push({ path: url.pathname, params: url.searchParams });
      if (opts.failUptime) {
        return HttpResponse.json(
          { success: false, error: 'Could not read the availability history', code: 'err.availability.read_failed' },
          { status: 500 },
        );
      }
      return HttpResponse.json({
        success: true,
        data: {
          from: '',
          to: '',
          availabilityPercent: 99.123,
          healthPercent: 97.5,
          upSeconds: 100,
          degradedSeconds: 2,
          downSeconds: 1,
          unknownSeconds: 0,
          observedSeconds: 103,
          untrackedSeconds: 0,
          trackedSince: '2026-12-01T00:00:00Z',
          transitions: 2,
          firstSeen: opts.firstSeen ?? '2026-12-01T00:00:00Z',
          ...opts.uptime,
        },
      });
    }),
    http.get('*/api/availability/sla', () => HttpResponse.json({ success: true, data: { items: [], total: 0 } })),
    http.get('*/api/availability/sla/targets', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/availability/timeline', ({ request }) => {
      const url = new URL(request.url);
      seen.push({ path: url.pathname, params: url.searchParams });
      return HttpResponse.json({
        success: true,
        data: {
          subjectType: 'container',
          subjectId: 'web',
          from: '',
          to: '',
          buckets: opts.buckets ?? [
            { from: '2026-12-01T00:00:00Z', to: '2026-12-02T00:00:00Z', status: 'up' },
            { from: '2026-12-02T00:00:00Z', to: '2026-12-03T00:00:00Z', status: 'down', detail: 'stopped' },
            {
              from: '2026-12-03T00:00:00Z',
              to: '2026-12-04T00:00:00Z',
              status: 'degraded',
              detail: 'CrashLoopBackOff',
            },
          ],
        },
      });
    }),
  );
  return seen;
}

describe('subject availability card', () => {
  afterEach(() => resetPermissions());

  it('asks for the subject in its environment and shows both figures and the strip', async () => {
    grantPermissions(['availability.view']);
    const seen = serve();
    renderWithProviders(
      <SubjectAvailabilityCard envId="env-1" subjectType="container" subjectId="web" titleKey="card.containerTitle" />,
    );
    expect(await screen.findByText('Uptime: 99.12% · Availability: 97.5% (of observed time)')).toBeInTheDocument();
    expect(screen.queryByText(/Tracking since/)).not.toBeInTheDocument();
    const timeline = seen.find((s) => s.path.endsWith('/timeline'));
    expect(timeline?.params.get('env')).toBe('env-1');
    expect(timeline?.params.get('subject_type')).toBe('container');
    expect(timeline?.params.get('subject_id')).toBe('web');
    expect(timeline?.params.get('buckets')).toBe(String(BUCKETS_FOR_WINDOW['30d']));
    // A host token is translated, a plugin's own detail is shown as given.
    expect(document.querySelector('[title*="Stopped"]')).not.toBeNull();
    expect(document.querySelector('[title*="CrashLoopBackOff"]')).not.toBeNull();
  });

  it('names the missing key to a viewer without availability.view and asks for nothing', async () => {
    grantPermissions(['containers.view']);
    const fetched = vi.fn();
    server.use(
      http.get('*/api/availability/*', () => {
        fetched();
        return HttpResponse.json({ success: true, data: {} });
      }),
    );
    renderWithProviders(
      <SubjectAvailabilityCard envId="env-1" subjectType="container" subjectId="web" titleKey="card.containerTitle" />,
    );
    expect(await screen.findByText('Requires the availability.view permission')).toBeInTheDocument();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(fetched).not.toHaveBeenCalled();
  });

  it("shows the server's own message when the history cannot be read", async () => {
    grantPermissions(['availability.view']);
    serve({ failUptime: true });
    renderWithProviders(
      <SubjectAvailabilityCard
        envId="env-1"
        subjectType="environment"
        subjectId="env-1"
        titleKey="card.environmentTitle"
      />,
    );
    expect(await screen.findByText('Could not load the availability history')).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getAllByText(/Could not read the availability history/).length).toBeGreaterThan(0),
    );
  });

  it('says when tracking began and draws untracked time apart from unknown time', async () => {
    grantPermissions(['availability.view']);
    serve({
      uptime: {
        upSeconds: 100,
        degradedSeconds: 0,
        downSeconds: 0,
        observedSeconds: 100,
        untrackedSeconds: 300,
        trackedSince: '2026-12-18T07:21:11Z',
      },
      buckets: [
        { from: '2026-12-16T00:00:00Z', to: '2026-12-17T00:00:00Z', status: '' },
        { from: '2026-12-17T00:00:00Z', to: '2026-12-18T00:00:00Z', status: 'unknown', detail: 'monitoring_gap' },
        { from: '2026-12-18T00:00:00Z', to: '2026-12-19T00:00:00Z', status: 'up', detail: 'healthy' },
      ],
    });
    renderWithProviders(
      <SubjectAvailabilityCard envId="env-1" subjectType="container" subjectId="web" titleKey="card.containerTitle" />,
    );
    expect(await screen.findByText(/Tracking since/)).toBeInTheDocument();
    expect(
      screen.getByText('The figures cover 25% of the last 30 days; the rest was not tracked yet.'),
    ).toBeInTheDocument();
    const untracked = document.querySelector('[title*="Not tracked yet"]');
    const unknown = document.querySelector('[title*="Not observed"]');
    expect(untracked?.querySelector('.border-dashed')).not.toBeNull();
    expect(unknown?.querySelector('.border-dashed')).toBeNull();
    expect(document.querySelector('[title*="Healthy"]')).not.toBeNull();
  });

  it('says so when a subject has no history yet, rather than drawing an empty strip', async () => {
    grantPermissions(['availability.view']);
    serve({ firstSeen: '' });
    renderWithProviders(
      <SubjectAvailabilityCard envId="env-1" subjectType="container" subjectId="new" titleKey="card.containerTitle" />,
    );
    expect(await screen.findByText('No availability history recorded yet')).toBeInTheDocument();
  });
});
