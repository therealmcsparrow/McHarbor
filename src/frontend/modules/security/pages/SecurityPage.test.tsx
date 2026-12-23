// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it } from 'vitest';
import '@core/router/modules';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import SecurityPage from './SecurityPage';

function open(url: string) {
  return renderWithProviders(
    <MemoryRouter initialEntries={[url]}>
      <SecurityPage />
    </MemoryRouter>,
  );
}

describe('what moved here from Settings', () => {
  beforeEach(() => {
    window.localStorage.clear();
    grantPermissions(['settings.view', 'settings.manage', 'users.view']);
    server.use(
      http.get('*/api/passkeys/settings', () =>
        HttpResponse.json({ success: true, data: { origin: '', host: '', forHost: 0, other: 0 } }),
      ),
      http.get('*', () => HttpResponse.json({ success: false, error: 'not stubbed' }, { status: 500 })),
    );
  });

  it('shows the encryption keys and the vault seal under Management', async () => {
    open('/security?tab=encryption');
    expect(await screen.findByRole('heading', { name: 'Encryption keys' })).toBeVisible();
    expect(screen.getByRole('heading', { name: /^Vault seal/ })).toBeVisible();
    expect(screen.getByRole('tab', { name: 'Management' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tab', { name: 'Encryption' })).toHaveAttribute('aria-selected', 'true');
  });

  it('shows passkeys under Authentication', async () => {
    open('/security?tab=password');
    expect(await screen.findByLabelText('Web address of McHarbor')).toBeVisible();
    expect(screen.getByRole('tab', { name: 'Authentication' })).toHaveAttribute('aria-selected', 'true');
  });
});
