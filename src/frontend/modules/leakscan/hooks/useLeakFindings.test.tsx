// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { useLeakFindings } from './useLeakscan';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

function Probe({ page }: { page: number }) {
  const findings = useLeakFindings({ status: 'open', page, perPage: 10 });
  return <p>{findings.data ? `${findings.data.total} total, page ${findings.data.page}` : 'loading'}</p>;
}

describe('useLeakFindings', () => {
  it('asks the server for the requested page, not the whole list', async () => {
    let seen = '';
    server.use(
      http.get('*/api/leakscan/findings', ({ request }) => {
        const url = new URL(request.url);
        seen = `${url.searchParams.get('page')}/${url.searchParams.get('per_page')}`;
        return HttpResponse.json({
          success: true,
          data: { items: [], total: 1103, page: Number(url.searchParams.get('page')), per_page: 10, total_pages: 111 },
        });
      }),
    );
    renderWithProviders(<Probe page={3} />);
    expect(await screen.findByText('1103 total, page 3')).toBeInTheDocument();
    expect(seen).toBe('3/10');
  });
});
