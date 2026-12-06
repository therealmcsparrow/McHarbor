// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { CatalogTrustBanner } from './CatalogTrustBanner';
import type { CatalogTrustSource } from '../types/plugins';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const base: CatalogTrustSource = {
  name: 'McHarbor catalog',
  url: 'https://example.invalid/Plugins/index.json',
  state: 'verified',
  root_version: 1,
  index_version: 1,
  timestamp_version: 1,
  using_stored_copy: false,
  checked_at: '2026-12-04T10:00:00Z',
};

function serve(sources: CatalogTrustSource[]) {
  server.use(
    http.get('*/api/appstore/plugins/catalog/trust', () => HttpResponse.json({ success: true, data: { sources } })),
  );
}

describe('CatalogTrustBanner', () => {
  it('shows the server message under a fixed title for a refused source', async () => {
    serve([{ ...base, state: 'refused', reason: 'expired', message: 'The plugin catalog signature has expired.' }]);
    renderWithProviders(<CatalogTrustBanner />);
    expect(
      await screen.findByText(/McHarbor catalog: The catalog was refused: its signature has expired/),
    ).toBeInTheDocument();
    expect(screen.getByText('The plugin catalog signature has expired.')).toBeInTheDocument();
  });

  it('says which stored copy is in use', async () => {
    serve([
      {
        ...base,
        state: 'stored_copy',
        reason: 'replayed',
        message: 'Older copy refused.',
        using_stored_copy: true,
        accepted_at: '2026-12-01T09:00:00Z',
      },
    ]);
    renderWithProviders(<CatalogTrustBanner />);
    expect(await screen.findByText(/Using the copy accepted on/)).toBeInTheDocument();
  });

  it('renders nothing for a verified or unverified source', async () => {
    serve([base, { ...base, name: 'Local', url: 'file:///x', state: 'unverified' }]);
    renderWithProviders(<CatalogTrustBanner />);
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByTestId('catalog-trust-banner')).toBeNull();
  });

  it('stays out of the way when the trust route fails', async () => {
    server.use(
      http.get('*/api/appstore/plugins/catalog/trust', () => HttpResponse.json({ success: false }, { status: 500 })),
    );
    renderWithProviders(<CatalogTrustBanner />);
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByTestId('catalog-trust-banner')).toBeNull();
  });
});
