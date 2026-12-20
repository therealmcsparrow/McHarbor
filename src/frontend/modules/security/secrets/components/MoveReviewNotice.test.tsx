// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { MoveReviewNotice } from './MoveReviewNotice';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const review = {
  secretId: 's1',
  fromFolder: 'ops',
  toFolder: 'prod',
  referenceCount: 2,
  movedBy: 'u1',
  movedAt: '2026-12-19T10:00:00Z',
};

function reviewIs(data: typeof review | null) {
  server.use(http.get('*/api/secrets/s1/move-review', () => HttpResponse.json({ success: true, data })));
}

describe('MoveReviewNotice', () => {
  it('says where the secret moved and lets a manager mark it reviewed', async () => {
    grantPermissions(['secrets.view', 'secrets.manage']);
    reviewIs(review);
    let cleared = false;
    server.use(
      http.delete('*/api/secrets/s1/move-review', ({ request }) => {
        cleared = new URL(request.url).searchParams.get('movedAt') === review.movedAt;
        return HttpResponse.json({ success: true, data: null });
      }),
    );
    renderWithProviders(<MoveReviewNotice secretId="s1" />);
    expect(await screen.findByText('Moved while in use')).toBeInTheDocument();
    expect(screen.getByText(/Moved from ops to prod .* while 2 resources used it/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Mark reviewed' }));
    await waitFor(() => expect(cleared).toBe(true));
  });

  it('offers no mark-reviewed button without secrets.manage', async () => {
    grantPermissions(['secrets.view']);
    reviewIs(review);
    renderWithProviders(<MoveReviewNotice secretId="s1" />);
    expect(await screen.findByText('Moved while in use')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mark reviewed' })).not.toBeInTheDocument();
  });

  it('shows nothing when no move waits for review', async () => {
    grantPermissions(['secrets.view', 'secrets.manage']);
    reviewIs(null);
    const { container } = renderWithProviders(<MoveReviewNotice secretId="s1" />);
    await waitFor(() => expect(container.textContent).toBe(''));
  });
});
