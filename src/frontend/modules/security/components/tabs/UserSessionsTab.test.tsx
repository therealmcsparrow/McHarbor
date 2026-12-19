// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';
import { UserSessionsTab } from './UserSessionsTab';

function serve(calls: string[]) {
  server.use(
    http.get('*/api/users/:id/sessions', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/users/:id/sign-ins', ({ request }) => {
      calls.push(new URL(request.url).pathname);
      return HttpResponse.json({
        success: true,
        data: {
          items: [
            {
              id: 'a1',
              createdAt: '2026-12-17T10:00:00Z',
              ipAddress: '198.51.100.20',
              browser: 'Firefox',
              userAgent: 'Firefox/133',
              succeeded: true,
            },
          ],
          total: 1,
          page: 1,
          per_page: 25,
          total_pages: 1,
        },
      });
    }),
  );
}

describe('UserSessionsTab sign-in history gate', () => {
  it('keeps the history from a user with users.view but not sessions.view, and says why', async () => {
    grantPermissions(['users.view']);
    const calls: string[] = [];
    serve(calls);
    renderWithProviders(<UserSessionsTab userId="u2" />);
    expect(
      await screen.findByText("You do not have permission to view this user's sign-in history."),
    ).toBeInTheDocument();
    expect(screen.queryByText('198.51.100.20')).not.toBeInTheDocument();
    expect(calls).toEqual([]);
  });

  it('shows the history to a user with sessions.view', async () => {
    grantPermissions(['sessions.view']);
    const calls: string[] = [];
    serve(calls);
    renderWithProviders(<UserSessionsTab userId="u2" />);
    expect(await screen.findByText('198.51.100.20')).toBeInTheDocument();
    expect(calls).toEqual(['/api/users/u2/sign-ins']);
  });
});
