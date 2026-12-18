// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { SecretPicker } from './SecretPicker';

// The Select menu's ScrollArea measures itself; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

const secret = (over: Partial<Secret>): Secret => ({
  id: 's1',
  name: 'GLOBAL_DB',
  kind: 'password',
  scope: 'global',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-12-18T00:00:00Z',
  updatedAt: '2026-12-18T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
  ...over,
});

function listSecrets(items: Secret[]) {
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({
        success: true,
        data: { items, total: items.length, page: 1, per_page: 100, total_pages: 1 },
      }),
    ),
  );
}

describe('SecretPicker', () => {
  it('offers only the secrets the user holds secrets.use on, naming the key on the rest', async () => {
    // secrets.use on env-a only: the env-a secret is usable, the global one needs a global grant.
    grantPermissions(['secrets.view'], { 'env-a': ['secrets.use'] });
    listSecrets([
      secret({}),
      secret({ id: 's2', name: 'TEAM_DB', scope: 'environment', environmentId: 'env-a' }),
    ]);
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(<SecretPicker value="" onChange={onChange} />);

    await user.click(await screen.findByRole('button', { name: 'Use a stored secret' }));
    const denied = (await screen.findByText(/GLOBAL_DB/)).closest('button');
    const allowed = screen.getByText(/TEAM_DB/).closest('button');
    expect(denied).toBeDisabled();
    expect(denied).toHaveAttribute('title', 'Requires the secrets.use permission');
    expect(allowed).toBeEnabled();

    await user.click(allowed as HTMLElement);
    expect(onChange).toHaveBeenCalledWith('${secret:TEAM_DB}');
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it('lets a global secrets.use grant pick a global secret', async () => {
    grantPermissions(['secrets.view', 'secrets.use']);
    listSecrets([secret({})]);
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(<SecretPicker value="" onChange={onChange} />);

    await user.click(await screen.findByRole('button', { name: 'Use a stored secret' }));
    await user.click(await screen.findByText(/GLOBAL_DB/));
    expect(onChange).toHaveBeenCalledWith('${secret:GLOBAL_DB}');
  });
});
