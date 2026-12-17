// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../test/render';
import { server } from '../../test/server';
import { SignInHistory } from './SignInHistory';

const FIREFOX = 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0';

function page(items: unknown[], pageNo = 1, totalPages = 1, total = items.length) {
  return HttpResponse.json({
    success: true,
    data: { items, total, page: pageNo, per_page: 25, total_pages: totalPages },
  });
}

function rowOf(text: string): HTMLElement {
  const row = screen.getByText(text).closest('tr');
  if (!row) throw new Error(`no table row holds ${text}`);
  return row;
}

describe('SignInHistory', () => {
  it('lists the caller’s own sign-ins with address, browser and a translated result', async () => {
    const seen: string[] = [];
    server.use(
      http.get('*/api/auth/sign-ins', ({ request }) => {
        seen.push(new URL(request.url).pathname);
        return page([
          {
            id: 'a1',
            createdAt: '2026-12-17T10:00:00Z',
            ipAddress: '198.51.100.20',
            browser: 'Firefox',
            userAgent: FIREFOX,
            succeeded: true,
          },
          {
            id: 'a2',
            createdAt: '2026-12-17T09:00:00Z',
            ipAddress: '203.0.113.7',
            browser: 'curl',
            userAgent: 'curl/8.5.0',
            succeeded: false,
            reason: 'invalid_credentials',
          },
        ]);
      }),
    );
    renderWithProviders(<SignInHistory userId={null} />);

    expect(await screen.findByText('198.51.100.20')).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: 'IP address' })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: 'Browser' })).toBeInTheDocument();
    expect(screen.getByText('Firefox')).toHaveAttribute('title', FIREFOX);
    const success = rowOf('198.51.100.20');
    const failure = rowOf('203.0.113.7');
    expect(within(success).getByText('Signed in')).toBeInTheDocument();
    expect(within(failure).getByText('Failed')).toBeInTheDocument();
    expect(within(failure).getByText('Wrong username or password')).toBeInTheDocument();
    expect(seen).toEqual(['/api/auth/sign-ins']);
    expect(document.body.textContent).not.toMatch(/signIns\./);
  });

  it('reads an administrator’s view from the named user’s route', async () => {
    let path = '';
    server.use(
      http.get('*/api/users/:id/sign-ins', ({ request }) => {
        path = new URL(request.url).pathname;
        return page([
          {
            id: 'b1',
            createdAt: '2026-12-17T10:00:00Z',
            ipAddress: '192.0.2.1',
            browser: '',
            userAgent: '',
            succeeded: false,
            reason: 'other',
          },
        ]);
      }),
    );
    renderWithProviders(<SignInHistory userId="u2" />);
    expect(await screen.findByText('192.0.2.1')).toBeInTheDocument();
    expect(path).toBe('/api/users/u2/sign-ins');
    expect(screen.getByText('Unknown client')).toBeInTheDocument();
    expect(screen.getByText('Refused')).toBeInTheDocument();
  });

  it('pages through the server-side history', async () => {
    const pages: string[] = [];
    server.use(
      http.get('*/api/auth/sign-ins', ({ request }) => {
        const p = new URL(request.url).searchParams.get('page') ?? '1';
        pages.push(p);
        return page(
          [
            {
              id: `p${p}`,
              createdAt: '2026-12-17T10:00:00Z',
              ipAddress: `10.0.0.${p}`,
              browser: 'Firefox',
              userAgent: FIREFOX,
              succeeded: true,
            },
          ],
          Number(p),
          2,
          26,
        );
      }),
    );
    renderWithProviders(<SignInHistory userId={null} />);
    expect(await screen.findByText('10.0.0.1')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /next/i }));
    expect(await screen.findByText('10.0.0.2')).toBeInTheDocument();
    expect(pages).toEqual(['1', '2']);
  });

  it('says so when nothing is recorded, and shows the server’s error when the read fails', async () => {
    server.use(http.get('*/api/auth/sign-ins', () => page([])));
    const { unmount } = renderWithProviders(<SignInHistory userId={null} />);
    expect(await screen.findByText('No sign-ins recorded yet')).toBeInTheDocument();
    unmount();

    server.use(
      http.get('*/api/auth/sign-ins', () =>
        HttpResponse.json(
          { success: false, error: 'Failed to list the sign-in history', code: 'err.user.signin_list_failed' },
          { status: 500 },
        ),
      ),
    );
    renderWithProviders(<SignInHistory userId={null} />);
    expect(await screen.findByText(/Failed to list the sign-in history/)).toBeInTheDocument();
  });
});
