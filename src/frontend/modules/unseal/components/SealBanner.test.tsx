// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { SealBanner } from './SealBanner';

function mount(sealed: boolean) {
  let served = false;
  server.use(
    http.get('*/api/seal/status', () => {
      served = true;
      return HttpResponse.json({
        success: true,
        data: { state: sealed ? 'sealed' : 'unsealed', sealed, enabled: true, nodeId: 'n1' },
      });
    }),
  );
  renderWithProviders(
    <MemoryRouter>
      <SealBanner />
    </MemoryRouter>,
  );
  return () => served;
}

describe('SealBanner', () => {
  it('tells every user the node is sealed and offers the unseal page', async () => {
    mount(true);
    expect(await screen.findByText('McHarbor is sealed')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unseal' })).toBeInTheDocument();
  });

  it('renders nothing once the status says the node is not sealed', async () => {
    const served = mount(false);
    await waitFor(() => expect(served()).toBe(true));
    await waitFor(() => expect(screen.queryByText('McHarbor is sealed')).not.toBeInTheDocument());
  });
});
