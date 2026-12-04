// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { ConfigRunsCard } from './ConfigRunsCard';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const failure = 'updating alert rule nightly: database is locked while writing the rule set';

function run(id: string, over: Record<string, unknown> = {}) {
  return {
    id,
    startedAt: '2026-12-01T08:00:00Z',
    finishedAt: '2026-12-01T08:00:02Z',
    user: 'operator',
    mode: 'apply',
    prune: false,
    created: 1,
    changed: 2,
    deleted: 0,
    skipped: 0,
    failed: 0,
    status: 'success',
    ...over,
  };
}

describe('ConfigRunsCard', () => {
  it('lists each recorded apply with its counts and status', async () => {
    server.use(
      http.get('*/api/config-sync/runs', () =>
        HttpResponse.json({
          success: true,
          data: { total: 2, items: [run('r1', { prune: true }), run('r2', { status: 'refused', user: 'ci' })] },
        }),
      ),
    );
    renderWithProviders(<ConfigRunsCard />);
    expect(await screen.findByText('ci')).toBeInTheDocument();
    expect(screen.getByText('Refused')).toBeInTheDocument();
    expect(screen.getByText('Prune')).toBeInTheDocument();
    expect(screen.getAllByText('1 created, 2 changed, 0 deleted')).toHaveLength(2);
  });

  it('keeps a failed run message behind the status icon rather than in the cell', async () => {
    server.use(
      http.get('*/api/config-sync/runs', () =>
        HttpResponse.json({
          success: true,
          data: { total: 1, items: [run('r1', { status: 'failed', failed: 1, error: failure })] },
        }),
      ),
    );
    renderWithProviders(<ConfigRunsCard />);
    expect(await screen.findByText('Failed', { selector: 'span,div' })).toBeInTheDocument();
    expect(screen.queryByText(failure)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /details|error/i }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(failure)).toBeInTheDocument();
  });

  it('shows the server message when the list is refused', async () => {
    server.use(
      http.get('*/api/config-sync/runs', () =>
        HttpResponse.json(
          { success: false, error: 'You do not have permission to perform this action' },
          { status: 403 },
        ),
      ),
    );
    renderWithProviders(<ConfigRunsCard />);
    expect(await screen.findByText(/do not have permission/i)).toBeInTheDocument();
  });

  it('asks for the next page when more runs exist', async () => {
    const seen: string[] = [];
    server.use(
      http.get('*/api/config-sync/runs', ({ request }) => {
        seen.push(new URL(request.url).searchParams.get('per_page') ?? '');
        return HttpResponse.json({ success: true, data: { total: 25, items: [run('r1')] } });
      }),
    );
    renderWithProviders(<ConfigRunsCard />);
    await userEvent.click(await screen.findByRole('button', { name: 'Show more (1 of 25)' }));
    await waitFor(() => expect(seen).toContain('20'));
    expect(seen[0]).toBe('10');
  });
});
