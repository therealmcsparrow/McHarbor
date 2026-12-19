// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import ScanDigestsPage from './ScanDigestsPage';
import type { ScanDigest } from '../hooks/useScanDigests';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

function digest(over: Partial<ScanDigest>): ScanDigest {
  return {
    id: 'd1',
    name: 'Weekly',
    enabled: true,
    environments: [],
    channels: ['ch-1', 'ch-2'],
    severityFloor: 'high',
    includeNew: true,
    fixableOnly: false,
    includeTotals: true,
    includeTopImages: true,
    topN: 10,
    sendWhenEmpty: false,
    cron: '0 8 * * 1',
    lastRunAt: '',
    lastResult: null,
    nextRunAt: '2026-12-21T07:00:00Z',
    createdAt: '2026-12-01T10:00:00Z',
    updatedAt: '2026-12-01T10:00:00Z',
    ...over,
  };
}

function serve(rows: ScanDigest[]) {
  server.use(http.get('*/api/scans/digests', () => HttpResponse.json({ success: true, data: rows })));
}

describe('ScanDigestsPage', () => {
  beforeEach(() => grantPermissions(['scans.view', 'scans.digests.manage']));

  it('shows each digest with a readable schedule, its next run and what the last run did', async () => {
    serve([
      digest({ lastRunAt: '2026-12-14T07:00:00Z', lastResult: { sent: 2, vulnerabilities: 9, new: 3 } }),
      digest({
        id: 'd2',
        name: 'Quiet',
        cron: '0 * * * *',
        lastRunAt: '2026-12-14T07:00:00Z',
        lastResult: { sent: 0, vulnerabilities: 0, new: 0, skipped: 'empty' },
      }),
      digest({ id: 'd3', name: 'Paused', enabled: false, nextRunAt: '' }),
    ]);
    renderWithProviders(<ScanDigestsPage />);
    const weekly = (await screen.findByText('Weekly')).closest('tr') as HTMLElement;
    expect(within(weekly).getByText('Sent to 2 channels')).toBeInTheDocument();
    // The cron is shown in words, never as the raw expression.
    expect(within(weekly).queryByText('0 8 * * 1')).not.toBeInTheDocument();
    expect(within(weekly).getByText('High and above', { exact: false })).toBeInTheDocument();

    const quiet = screen.getByText('Quiet').closest('tr') as HTMLElement;
    expect(within(quiet).getByText('Nothing to report')).toBeInTheDocument();

    const paused = screen.getByText('Paused').closest('tr') as HTMLElement;
    expect(within(paused).getByText('Off')).toBeInTheDocument();
    expect(within(paused).getByText('Not run yet')).toBeInTheDocument();
  });

  it('puts a failed run behind the status error icon instead of truncating it into the row', async () => {
    const reason = 'ch-9: the webhook refused the digest with a very long explanation that must never be cut';
    serve([
      digest({
        lastRunAt: '2026-12-14T07:00:00Z',
        lastResult: { sent: 1, vulnerabilities: 4, new: 1, failed: [reason] },
      }),
    ]);
    const user = userEvent.setup();
    renderWithProviders(<ScanDigestsPage />);
    await screen.findByText('Weekly');
    expect(screen.queryByText(reason)).not.toBeInTheDocument();
    await user.click(screen.getAllByRole('button', { name: /error|details/i })[0] as HTMLElement);
    expect(await screen.findByText(reason, { exact: false })).toBeInTheDocument();
  });

  it('disables creating and changing digests without scans.digests.manage, but still lists them', async () => {
    grantPermissions(['scans.view']);
    serve([digest({})]);
    renderWithProviders(<ScanDigestsPage />);
    await screen.findByText('Weekly');
    expect(screen.getByRole('button', { name: 'Edit' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Delete digest' })).toBeDisabled();
  });
});
