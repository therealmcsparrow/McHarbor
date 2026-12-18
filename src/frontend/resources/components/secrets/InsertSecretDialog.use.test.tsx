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
import { InsertSecretDialog } from './InsertSecretDialog';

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

describe('InsertSecretDialog', () => {
  it('greys out a secret the user may not use where it lives, and inserts one they may', async () => {
    // secrets.use on env-a only: saving the global secret's reference would be refused.
    grantPermissions(['secrets.view'], { 'env-a': ['secrets.use'] });
    server.use(
      http.get('*/api/secrets', () =>
        HttpResponse.json({
          success: true,
          data: {
            items: [secret({}), secret({ id: 's2', name: 'TEAM_DB', scope: 'environment', environmentId: 'env-a' })],
            total: 2,
            page: 1,
            per_page: 100,
            total_pages: 1,
          },
        }),
      ),
    );
    const user = userEvent.setup();
    const onSelect = vi.fn();
    renderWithProviders(<InsertSecretDialog open onOpenChange={vi.fn()} onSelect={onSelect} />);

    const denied = (await screen.findByText('GLOBAL_DB')).closest('button');
    const allowed = screen.getByText('TEAM_DB').closest('button');
    expect(denied).toBeDisabled();
    expect(allowed).toBeEnabled();

    await user.click(allowed as HTMLElement);
    expect(onSelect).toHaveBeenCalledWith('${secret:TEAM_DB}', expect.objectContaining({ id: 's2' }));
  });
});
